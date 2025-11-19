package integration

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	prdomain "pr-auto-reviewer/internal/domain/pr"
	teamdomain "pr-auto-reviewer/internal/domain/team"
	"pr-auto-reviewer/internal/infrastructure/postgres"
)

func startPostgresContainer(ctx context.Context, t *testing.T) (tc.Container, string) {
	req := tc.ContainerRequest{
		Image:        "postgres:15",
		Env:          map[string]string{"POSTGRES_DB": "pr_auto", "POSTGRES_USER": "postgres", "POSTGRES_PASSWORD": "postgres"},
		ExposedPorts: []string{"5432/tcp"},
		WaitingFor:   wait.ForListeningPort("5432/tcp").WithStartupTimeout(60 * time.Second),
	}
	container, err := tc.GenericContainer(ctx, tc.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	require.NoError(t, err)

	host, err := container.Host(ctx)
	require.NoError(t, err)
	mappedPort, err := container.MappedPort(ctx, "5432")
	require.NoError(t, err)

	dsn := fmt.Sprintf("postgres://postgres:postgres@%s:%s/pr_auto?sslmode=disable", host, mappedPort.Port())
	return container, dsn
}

func connectWithRetry(t *testing.T, dsn string, attempts int, delay time.Duration) *sqlx.DB {
	var db *sqlx.DB
	var err error
	for i := 0; i < attempts; i++ {
		db, err = sqlx.Connect("postgres", dsn)
		if err == nil {
			db.SetConnMaxLifetime(time.Minute)
			db.SetMaxOpenConns(10)
			db.SetMaxIdleConns(10)
			return db
		}
		time.Sleep(delay)
	}
	t.Fatalf("cannot connect to postgres after %d attempts: %v", attempts, err)
	return nil
}

func applySQLFile(t *testing.T, db *sql.DB, path string) {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Split(bufio.ScanLines)
	var sb strings.Builder
	for scanner.Scan() {
		sb.WriteString(scanner.Text())
		sb.WriteByte('\n')
	}
	require.NoError(t, scanner.Err())

	sqlText := sb.String()
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		return
	}

	if _, err := db.Exec(sqlText); err != nil {
		t.Fatalf("failed to exec migration %s: %v", path, err)
	}
}

func findMigrationsDir(t *testing.T) string {
	_, callerFile, _, ok := runtime.Caller(0)
	if ok {
		dir := filepath.Dir(callerFile)
		for i := 0; i < 7; i++ {
			candidate := filepath.Join(dir, "internal", "infrastructure", "postgres", "migrations")
			if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	cwd, err := os.Getwd()
	if err == nil {
		candidate := filepath.Join(cwd, "internal", "infrastructure", "postgres", "migrations")
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			return candidate
		}
	}

	possible := []string{
		"internal/infrastructure/postgres/migrations",
		"./internal/infrastructure/postgres/migrations",
		"../internal/infrastructure/postgres/migrations",
	}
	for _, p := range possible {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
	}
	return ""
}

func mustExecMigrationsFromDir(t *testing.T, db *sqlx.DB) {
	t.Helper()
	dir := findMigrationsDir(t)
	require.NotEmpty(t, dir, "migrations directory not found; looked relative to test file and CWD")

	entries := []string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".sql") {
			entries = append(entries, path)
		}
		return nil
	})
	require.NoError(t, err)
	sort.Strings(entries)
	require.NotEmpty(t, entries, "no .sql files in migrations dir: %s", dir)

	sqlDB := db.DB
	for _, p := range entries {
		t.Logf("applying migration: %s", p)
		applySQLFile(t, sqlDB, p)
	}
}

func TestIntegration_Workflow(t *testing.T) {
	ctx := context.Background()

	container, dsn := startPostgresContainer(ctx, t)
	defer func() {
		_ = container.Terminate(ctx)
	}()

	db := connectWithRetry(t, dsn, 15, 1*time.Second)
	defer db.Close()

	mustExecMigrationsFromDir(t, db)

	repo := postgres.NewPostgresRepo(db)

	team := teamdomain.Team{
		TeamName: "it-team",
		Members: []teamdomain.TeamMember{
			{UserID: "t_u1", Username: "Alice", IsActive: true},
			{UserID: "t_u2", Username: "Bob", IsActive: true},
			{UserID: "t_u3", Username: "Carol", IsActive: true},
		},
	}
	err := repo.CreateTeam(ctx, team)
	require.NoError(t, err)

	gotTeam, err := repo.GetTeam(ctx, "it-team")
	require.NoError(t, err)
	require.Equal(t, "it-team", gotTeam.TeamName)
	require.Len(t, gotTeam.Members, 3)

	prObj := prdomain.PullRequest{
		PullRequestID:   "int-pr-1",
		PullRequestName: "Add feature X",
		AuthorID:        "t_u1",
		Status:          prdomain.StatusOpen,
	}
	created, err := repo.CreatePR(ctx, prObj)
	require.NoError(t, err)
	require.Equal(t, prObj.PullRequestID, created.PullRequestID)
	for _, rev := range created.AssignedReviewers {
		require.NotEqual(t, "t_u1", rev)
	}
	require.LessOrEqual(t, len(created.AssignedReviewers), 2)

	if len(created.AssignedReviewers) > 0 {
		old := created.AssignedReviewers[0]
		newUser, updatedPR, err := repo.ReassignReviewer(ctx, prObj.PullRequestID, old)
		require.NoError(t, err)
		require.NotEqual(t, old, newUser)
		found := false
		for _, u := range updatedPR.AssignedReviewers {
			if u == newUser {
				found = true
			}
		}
		require.True(t, found)
	}

	mergedOnce, err := repo.MergePR(ctx, prObj.PullRequestID)
	require.NoError(t, err)
	require.Equal(t, prdomain.StatusMerged, mergedOnce.Status)

	mergedTwice, err := repo.MergePR(ctx, prObj.PullRequestID)
	require.NoError(t, err)
	require.Equal(t, prdomain.StatusMerged, mergedTwice.Status)

	stats, err := repo.GetStats(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, stats.TotalPRs, 1)
	require.NotNil(t, stats.AssignmentsByUser)
}
