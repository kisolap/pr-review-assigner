package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	domainerrors "pr-auto-reviewer/internal/domain/domain_errs"
	prdomain "pr-auto-reviewer/internal/domain/pr"
)

type PullRequestService interface {
	Create(ctx context.Context, prObj prdomain.PullRequest) (prdomain.PullRequest, error)
	Merge(ctx context.Context, pullRequestID string) (prdomain.PullRequest, error)
	Reassign(ctx context.Context, pullRequestID, oldUserID string) (string, prdomain.PullRequest, error)
	Stats(ctx context.Context) (prdomain.Stats, error)
}

type PullRequestHandler struct {
	service PullRequestService
}

func NewPullRequestHandler(s PullRequestService) *PullRequestHandler {
	return &PullRequestHandler{service: s}
}

func (h *PullRequestHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/pullRequest/create", h.CreatePR)
	mux.HandleFunc("/pullRequest/merge", h.MergePR)
	mux.HandleFunc("/pullRequest/reassign", h.ReassignReviewer)
	mux.HandleFunc("/pullRequest/stats", h.Stats)
}

type createPRRequest struct {
	PullRequestID   string `json:"pull_request_id"`
	PullRequestName string `json:"pull_request_name"`
	AuthorID        string `json:"author_id"`
}

type createPRResponse struct {
	PR prdomain.PullRequest `json:"pr"`
}

type mergePRRequest struct {
	PullRequestID string `json:"pull_request_id"`
}

type mergePRResponse struct {
	PR prdomain.PullRequest `json:"pr"`
}

type reassignRequest struct {
	PullRequestID string `json:"pull_request_id"`
	OldUserID     string `json:"old_user_id"`
}

type reassignResponse struct {
	PR         prdomain.PullRequest `json:"pr"`
	ReplacedBy string               `json:"replaced_by"`
}

// CreatePR handles POST /pullRequest/create
// Expects body: { pull_request_id, pull_request_name, author_id }
func (h *PullRequestHandler) CreatePR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req createPRRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}
	if req.PullRequestID == "" || req.PullRequestName == "" || req.AuthorID == "" {
		writeError(w, "INVALID_INPUT", "pull_request_id, pull_request_name and author_id are required", http.StatusBadRequest)
		return
	}

	prObj := prdomain.PullRequest{
		PullRequestID:   req.PullRequestID,
		PullRequestName: req.PullRequestName,
		AuthorID:        req.AuthorID,
	}

	created, err := h.service.Create(r.Context(), prObj)
	if err != nil {
		switch {
		case errors.Is(err, domainerrors.ErrPRExists):
			writeError(w, "PR_EXISTS", "PR id already exists", http.StatusConflict)
			return
		case errors.Is(err, domainerrors.ErrNotFound):
			writeError(w, "NOT_FOUND", "author or team not found", http.StatusNotFound)
			return
		case errors.Is(err, domainerrors.ErrInvalidInput):
			writeError(w, "INVALID_INPUT", err.Error(), http.StatusBadRequest)
			return
		default:
			writeError(w, "NOT_FOUND", err.Error(), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(createPRResponse{PR: created})
}

// MergePR handles POST /pullRequest/merge
// Expects body: { pull_request_id }
func (h *PullRequestHandler) MergePR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req mergePRRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}
	if req.PullRequestID == "" {
		writeError(w, "INVALID_INPUT", "pull_request_id is required", http.StatusBadRequest)
		return
	}

	updated, err := h.service.Merge(r.Context(), req.PullRequestID)
	if err != nil {
		if errors.Is(err, domainerrors.ErrNotFound) {
			writeError(w, "NOT_FOUND", "pull request not found", http.StatusNotFound)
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
	_ = json.NewEncoder(w).Encode(mergePRResponse{PR: updated})
}

// ReassignReviewer handles POST /pullRequest/reassign
// Expects body: { pull_request_id, old_user_id }
func (h *PullRequestHandler) ReassignReviewer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req reassignRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}
	if req.PullRequestID == "" || req.OldUserID == "" {
		writeError(w, "INVALID_INPUT", "pull_request_id and old_user_id are required", http.StatusBadRequest)
		return
	}

	newUser, updated, err := h.service.Reassign(r.Context(), req.PullRequestID, req.OldUserID)
	if err != nil {
		switch {
		case errors.Is(err, domainerrors.ErrNotFound):
			writeError(w, "NOT_FOUND", "pull request or user not found", http.StatusNotFound)
			return
		case errors.Is(err, domainerrors.ErrPRMerged):
			writeError(w, "PR_MERGED", "cannot reassign on merged PR", http.StatusConflict)
			return
		case errors.Is(err, domainerrors.ErrNotAssigned):
			writeError(w, "NOT_ASSIGNED", "reviewer is not assigned to this PR", http.StatusConflict)
			return
		case errors.Is(err, domainerrors.ErrNoCandidate):
			writeError(w, "NO_CANDIDATE", "no active replacement candidate in team", http.StatusConflict)
			return
		case errors.Is(err, domainerrors.ErrInvalidInput):
			writeError(w, "INVALID_INPUT", err.Error(), http.StatusBadRequest)
			return
		default:
			writeError(w, "NOT_FOUND", err.Error(), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(reassignResponse{PR: updated, ReplacedBy: newUser})
}

// Stats handles GET /pullRequest/stats
func (h *PullRequestHandler) Stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	stats, err := h.service.Stats(r.Context())
	if err != nil {
		writeError(w, "NOT_FOUND", err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(stats)
}
