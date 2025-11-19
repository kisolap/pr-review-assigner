package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	domainerrors "pr-auto-reviewer/internal/domain/domain_errs"
	"pr-auto-reviewer/internal/domain/team"
)

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type TeamService interface {
	CreateTeam(ctx context.Context, t team.Team) (team.Team, error)
	GetTeam(ctx context.Context, teamName string) (team.Team, error)
}

type TeamHandler struct {
	service TeamService
}

func NewTeamHandler(s TeamService) *TeamHandler {
	return &TeamHandler{service: s}
}

func (h *TeamHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/team/add", h.AddTeam)
	mux.HandleFunc("/team/get", h.GetTeam)
}

// AddTeam implements POST /team/add
// Expects JSON body matching model/team.Team
func (h *TeamHandler) AddTeam(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var t team.Team
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	created, err := h.service.CreateTeam(r.Context(), t)
	if err != nil {
		if errors.Is(err, domainerrors.ErrTeamExists) {
			writeError(w, "TEAM_EXISTS", "team_name already exists", http.StatusBadRequest)
			return
		}
		if errors.Is(err, domainerrors.ErrInvalidInput) {
			writeError(w, "INVALID_INPUT", err.Error(), http.StatusBadRequest)
			return
		}
		writeError(w, "NOT_FOUND", err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	resp := map[string]team.Team{"team": created}
	_ = json.NewEncoder(w).Encode(resp)
}

// GetTeam implements GET /team/get?team_name=...
func (h *TeamHandler) GetTeam(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query().Get("team_name")
	if q == "" {
		writeError(w, "INVALID_REQUEST", "team_name query parameter required", http.StatusBadRequest)
		return
	}

	t, err := h.service.GetTeam(r.Context(), q)
	if err != nil {
		if errors.Is(err, domainerrors.ErrNotFound) {
			writeError(w, "NOT_FOUND", "team not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, domainerrors.ErrInvalidInput) {
			writeError(w, "INVALID_INPUT", err.Error(), http.StatusBadRequest)
			return
		}
		writeError(w, "NOT_FOUND", err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(t)
}

func writeError(w http.ResponseWriter, code, message string, httpStatus int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(ErrorResponse{Error: ErrorBody{Code: code, Message: message}})
}
