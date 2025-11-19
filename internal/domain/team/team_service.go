package team

import (
	"context"
	"fmt"
	"strings"

	domainerrors "pr-auto-reviewer/internal/domain/domain_errs"
)

type TeamRepo interface {
	CreateTeam(ctx context.Context, t Team) error
	GetTeam(ctx context.Context, teamName string) (Team, error)
}

type TeamService struct {
	repo TeamRepo
}

func NewTeamService(r TeamRepo) *TeamService {
	return &TeamService{repo: r}
}

func (s *TeamService) CreateTeam(ctx context.Context, t Team) (Team, error) {
	if strings.TrimSpace(t.TeamName) == "" {
		return Team{}, fmt.Errorf("%w: team_name is empty", domainerrors.ErrInvalidInput)
	}
	for i, m := range t.Members {
		if strings.TrimSpace(m.UserID) == "" {
			return Team{}, fmt.Errorf("%w: member[%d].user_id is empty", domainerrors.ErrInvalidInput, i)
		}
		if strings.TrimSpace(m.Username) == "" {
			return Team{}, fmt.Errorf("%w: member[%d].username is empty", domainerrors.ErrInvalidInput, i)
		}
	}

	if err := s.repo.CreateTeam(ctx, t); err != nil {
		return Team{}, err
	}

	created, err := s.repo.GetTeam(ctx, t.TeamName)
	if err != nil {
		return Team{}, err
	}
	return created, nil
}

func (s *TeamService) GetTeam(ctx context.Context, teamName string) (Team, error) {
	if strings.TrimSpace(teamName) == "" {
		return Team{}, fmt.Errorf("%w: team_name is empty", domainerrors.ErrInvalidInput)
	}
	return s.repo.GetTeam(ctx, teamName)
}
