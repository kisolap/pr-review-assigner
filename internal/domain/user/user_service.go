package user

import (
	"context"
	"errors"
	"fmt"

	"pr-auto-reviewer/internal/domain/pr"
)

type UserRepo interface {
	SetUserActive(ctx context.Context, userID string, isActive bool) (User, error)
	GetPRsByReviewer(ctx context.Context, userID string) ([]pr.PullRequestShort, error)
}

type UserService struct {
	repo UserRepo
}

func NewUserService(r UserRepo) *UserService {
	return &UserService{repo: r}
}

var ErrInvalidInput = errors.New("invalid input")

func (s *UserService) SetIsActive(ctx context.Context, userID string, isActive bool) (User, error) {
	if userID == "" {
		return User{}, fmt.Errorf("%w: user_id is empty", ErrInvalidInput)
	}
	return s.repo.SetUserActive(ctx, userID, isActive)
}

func (s *UserService) GetAssignedPRs(ctx context.Context, userID string) ([]pr.PullRequestShort, error) {
	if userID == "" {
		return nil, fmt.Errorf("%w: user_id is empty", ErrInvalidInput)
	}
	return s.repo.GetPRsByReviewer(ctx, userID)
}
