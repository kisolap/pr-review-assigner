package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"pr-auto-reviewer/internal/app/handler"
	prservice "pr-auto-reviewer/internal/domain/pr"
	teamservice "pr-auto-reviewer/internal/domain/team"
	userservice "pr-auto-reviewer/internal/domain/user"
	"pr-auto-reviewer/internal/infrastructure/postgres"
)

func main() {
	dsn := getEnv("DATABASE_URL", "postgres://postgres:postgres@db:5432/pr_auto?sslmode=disable")
	listen := getEnv("LISTEN_ADDR", ":8080")

	db, err := connectDBWithRetry(dsn, 10, time.Second)
	if err != nil {
		log.Fatalf("failed to connect to db: %v", err)
	}
	defer db.Close()

	repo := postgres.NewPostgresRepo(db)

	teamSvc := teamservice.NewTeamService(repo)
	userSvc := userservice.NewUserService(repo)
	prSvc := prservice.NewPullRequestService(repo)

	teamHandler := handler.NewTeamHandler(teamSvc)
	userHandler := handler.NewUserHandler(userSvc)
	prHandler := handler.NewPullRequestHandler(prSvc)

	mux := http.NewServeMux()

	teamHandler.RegisterRoutes(mux)
	userHandler.RegisterRoutes(mux)
	prHandler.RegisterRoutes(mux)

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{
		Addr:         listen,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", listen)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Println("shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("server shutdown error: %v", err)
	}
	log.Println("server stopped")
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func connectDBWithRetry(dsn string, attempts int, delay time.Duration) (*sqlx.DB, error) {
	var db *sqlx.DB
	var err error
	for i := 0; i < attempts; i++ {
		db, err = sqlx.Connect("postgres", dsn)
		if err == nil {
			db.SetConnMaxLifetime(time.Minute * 5)
			db.SetMaxOpenConns(25)
			db.SetMaxIdleConns(25)
			return db, nil
		}
		log.Printf("db connect attempt %d/%d failed: %v", i+1, attempts, err)
		time.Sleep(delay)
	}
	return nil, err
}
