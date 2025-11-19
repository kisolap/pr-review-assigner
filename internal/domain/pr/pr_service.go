package pr

import (
	"context"
	"fmt"

	domainerrors "pr-auto-reviewer/internal/domain/domain_errs"
)

type PRRepo interface {
	CreatePR(ctx context.Context, prObj PullRequest) (PullRequest, error)
	MergePR(ctx context.Context, pullRequestID string) (PullRequest, error)
	ReassignReviewer(ctx context.Context, pullRequestID, oldUserID string) (string, PullRequest, error)
	GetPRsByReviewer(ctx context.Context, userID string) ([]PullRequestShort, error)
	GetStats(ctx context.Context) (Stats, error)
}

type PullRequestService struct {
	repo PRRepo
}

func NewPullRequestService(r PRRepo) *PullRequestService {
	return &PullRequestService{repo: r}
}

func (s *PullRequestService) Create(ctx context.Context, prObj PullRequest) (PullRequest, error) {
	if prObj.PullRequestID == "" {
		return PullRequest{}, fmt.Errorf("%w: pull_request_id is empty", domainerrors.ErrInvalidInput)
	}
	if prObj.PullRequestName == "" {
		return PullRequest{}, fmt.Errorf("%w: pull_request_name is empty", domainerrors.ErrInvalidInput)
	}
	if prObj.AuthorID == "" {
		return PullRequest{}, fmt.Errorf("%w: author_id is empty", domainerrors.ErrInvalidInput)
	}

	if prObj.Status == "" {
		prObj.Status = StatusOpen
	}

	return s.repo.CreatePR(ctx, prObj)
}

func (s *PullRequestService) Merge(ctx context.Context, pullRequestID string) (PullRequest, error) {
	if pullRequestID == "" {
		return PullRequest{}, fmt.Errorf("%w: pull_request_id is empty", domainerrors.ErrInvalidInput)
	}
	return s.repo.MergePR(ctx, pullRequestID)
}

func (s *PullRequestService) Reassign(ctx context.Context, pullRequestID, oldUserID string) (string, PullRequest, error) {
	if pullRequestID == "" {
		return "", PullRequest{}, fmt.Errorf("%w: pull_request_id is empty", domainerrors.ErrInvalidInput)
	}
	if oldUserID == "" {
		return "", PullRequest{}, fmt.Errorf("%w: old_user_id is empty", domainerrors.ErrInvalidInput)
	}
	newUser, updated, err := s.repo.ReassignReviewer(ctx, pullRequestID, oldUserID)
	if err != nil {
		return "", PullRequest{}, err
	}
	return newUser, updated, nil
}

func (s *PullRequestService) GetAssigned(ctx context.Context, userID string) ([]PullRequestShort, error) {
	if userID == "" {
		return nil, fmt.Errorf("%w: user_id is empty", domainerrors.ErrInvalidInput)
	}
	return s.repo.GetPRsByReviewer(ctx, userID)
}

func (s *PullRequestService) Stats(ctx context.Context) (Stats, error) {
	return s.repo.GetStats(ctx)
}
