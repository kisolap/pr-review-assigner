package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	domainerrors "pr-auto-reviewer/internal/domain/domain_errs"
	"pr-auto-reviewer/internal/domain/pr"
	userdomain "pr-auto-reviewer/internal/domain/user"
)

type UserService interface {
	SetIsActive(ctx context.Context, userID string, isActive bool) (userdomain.User, error)
	GetAssignedPRs(ctx context.Context, userID string) ([]pr.PullRequestShort, error)
}

type UserHandler struct {
	service UserService
}

func NewUserHandler(s UserService) *UserHandler {
	return &UserHandler{service: s}
}

func (h *UserHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/users/setIsActive", h.SetIsActive)
	mux.HandleFunc("/users/getReview", h.GetReview)
}

type setIsActiveRequest struct {
	UserID   string `json:"user_id"`
	IsActive bool   `json:"is_active"`
}

type setIsActiveResponse struct {
	User userdomain.User `json:"user"`
}

type getReviewResponse struct {
	UserID       string                `json:"user_id"`
	PullRequests []pr.PullRequestShort `json:"pull_requests"`
}

// SetIsActive handles POST /users/setIsActive
// Request body: { user_id: string, is_active: bool }
// Response: { user: User }
func (h *UserHandler) SetIsActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req setIsActiveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}
	if req.UserID == "" {
		writeError(w, "INVALID_INPUT", "user_id is required", http.StatusBadRequest)
		return
	}

	u, err := h.service.SetIsActive(r.Context(), req.UserID, req.IsActive)
	if err != nil {
		if errors.Is(err, domainerrors.ErrNotFound) {
			writeError(w, "NOT_FOUND", "user not found", http.StatusNotFound)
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
	_ = json.NewEncoder(w).Encode(setIsActiveResponse{User: u})
}

// GetReview handles GET /users/getReview?user_id=...
// Response: { user_id: string, pull_requests: [PullRequestShort] }
func (h *UserHandler) GetReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		writeError(w, "INVALID_REQUEST", "user_id query parameter required", http.StatusBadRequest)
		return
	}

	prs, err := h.service.GetAssignedPRs(r.Context(), userID)
	if err != nil {
		if errors.Is(err, domainerrors.ErrNotFound) {
			writeError(w, "NOT_FOUND", "user not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, domainerrors.ErrInvalidInput) {
			writeError(w, "INVALID_INPUT", err.Error(), http.StatusBadRequest)
			return
		}
		writeError(w, "NOT_FOUND", err.Error(), http.StatusInternalServerError)
		return
	}

	resp := getReviewResponse{
		UserID:       userID,
		PullRequests: prs,
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}
