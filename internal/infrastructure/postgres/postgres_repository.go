package postgres

import (
	"context"
	"database/sql"
	"math/rand"
	"time"

	"github.com/jmoiron/sqlx"

	domainerrors "pr-auto-reviewer/internal/domain/domain_errs"
	pr "pr-auto-reviewer/internal/domain/pr"
	team "pr-auto-reviewer/internal/domain/team"
	user "pr-auto-reviewer/internal/domain/user"
)

type PostgresRepo struct {
	db *sqlx.DB
}

func NewPostgresRepo(db *sqlx.DB) *PostgresRepo {
	return &PostgresRepo{db: db}
}

func init() {
	rand.Seed(time.Now().UnixNano())
}

func (r *PostgresRepo) CreateTeam(ctx context.Context, t team.Team) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var existing string
	err = tx.GetContext(ctx, &existing, "SELECT team_name FROM teams WHERE team_name=$1", t.TeamName)
	if err == nil {
		return domainerrors.ErrTeamExists
	}
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	if _, err := tx.ExecContext(ctx, "INSERT INTO teams(team_name) VALUES($1)", t.TeamName); err != nil {
		return err
	}

	for _, m := range t.Members {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO users(user_id, username, team_name, is_active)
			 VALUES($1,$2,$3,$4)
			 ON CONFLICT (user_id) DO UPDATE SET username=EXCLUDED.username, team_name=EXCLUDED.team_name, is_active=EXCLUDED.is_active`,
			m.UserID, m.Username, t.TeamName, m.IsActive)
		if err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (r *PostgresRepo) GetTeam(ctx context.Context, teamName string) (team.Team, error) {
	var t team.Team

	var tn string
	if err := r.db.GetContext(ctx, &tn, "SELECT team_name FROM teams WHERE team_name=$1", teamName); err != nil {
		if err == sql.ErrNoRows {
			return t, domainerrors.ErrNotFound
		}
		return t, err
	}

	var members []team.TeamMember
	if err := r.db.SelectContext(ctx, &members, "SELECT user_id, username, is_active FROM users WHERE team_name=$1 ORDER BY user_id", teamName); err != nil {
		return t, err
	}

	t.TeamName = tn
	t.Members = members
	return t, nil
}

func (r *PostgresRepo) SetUserActive(ctx context.Context, userID string, isActive bool) (user.User, error) {
	var u user.User

	res, err := r.db.ExecContext(ctx, "UPDATE users SET is_active=$1 WHERE user_id=$2", isActive, userID)
	if err != nil {
		return u, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return u, err
	}
	if rows == 0 {
		return u, domainerrors.ErrNotFound
	}

	if err := r.db.GetContext(ctx, &u, "SELECT user_id, username, team_name, is_active FROM users WHERE user_id=$1", userID); err != nil {
		if err == sql.ErrNoRows {
			return u, domainerrors.ErrNotFound
		}
		return u, err
	}
	return u, nil
}

func (r *PostgresRepo) CreatePR(ctx context.Context, prObj pr.PullRequest) (pr.PullRequest, error) {
	var out pr.PullRequest

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()

	var tmp string
	err = tx.GetContext(ctx, &tmp, "SELECT pull_request_id FROM pull_requests WHERE pull_request_id=$1", prObj.PullRequestID)
	if err == nil {
		return out, domainerrors.ErrPRExists
	}
	if err != nil && err != sql.ErrNoRows {
		return out, err
	}

	var author user.User
	err = tx.GetContext(ctx, &author, "SELECT user_id, username, team_name, is_active FROM users WHERE user_id=$1", prObj.AuthorID)
	if err != nil {
		if err == sql.ErrNoRows {
			return out, domainerrors.ErrNotFound
		}
		return out, err
	}

	var candidates []string
	if err := tx.SelectContext(ctx, &candidates,
		"SELECT user_id FROM users WHERE team_name=$1 AND is_active=true AND user_id<>$2", author.TeamName, author.UserID); err != nil {
		return out, err
	}

	pick := pickN(candidates, 2)

	if _, err := tx.ExecContext(ctx, "INSERT INTO pull_requests(pull_request_id, pull_request_name, author_id, status) VALUES($1,$2,$3,$4)",
		prObj.PullRequestID, prObj.PullRequestName, prObj.AuthorID, string(prObj.Status)); err != nil {
		return out, err
	}

	for _, uid := range pick {
		if _, err := tx.ExecContext(ctx, "INSERT INTO pr_reviewers(pull_request_id, user_id) VALUES($1,$2)", prObj.PullRequestID, uid); err != nil {
			return out, err
		}
	}

	if err := tx.GetContext(ctx, &out, "SELECT pull_request_id, pull_request_name, author_id, status, created_at, merged_at FROM pull_requests WHERE pull_request_id=$1", prObj.PullRequestID); err != nil {
		return out, err
	}
	var revs []string
	if err := tx.SelectContext(ctx, &revs, "SELECT user_id FROM pr_reviewers WHERE pull_request_id=$1 ORDER BY user_id", prObj.PullRequestID); err != nil {
		return out, err
	}
	out.AssignedReviewers = revs

	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

func (r *PostgresRepo) MergePR(ctx context.Context, pullRequestID string) (pr.PullRequest, error) {
	var out pr.PullRequest

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.GetContext(ctx, &status, "SELECT status FROM pull_requests WHERE pull_request_id=$1 FOR UPDATE", pullRequestID)
	if err != nil {
		if err == sql.ErrNoRows {
			return out, domainerrors.ErrNotFound
		}
		return out, err
	}

	if status == string(pr.StatusMerged) {
		var p pr.PullRequest
		if err := tx.GetContext(ctx, &p, "SELECT pull_request_id, pull_request_name, author_id, status, created_at, merged_at FROM pull_requests WHERE pull_request_id=$1", pullRequestID); err != nil {
			return out, err
		}
		var revs []string
		if err := tx.SelectContext(ctx, &revs, "SELECT user_id FROM pr_reviewers WHERE pull_request_id=$1 ORDER BY user_id", pullRequestID); err != nil {
			return out, err
		}
		p.AssignedReviewers = revs
		if err := tx.Commit(); err != nil {
			return out, err
		}
		return p, nil
	}

	if _, err := tx.ExecContext(ctx, "UPDATE pull_requests SET status=$1, merged_at=now() WHERE pull_request_id=$2", string(pr.StatusMerged), pullRequestID); err != nil {
		return out, err
	}

	if err := tx.GetContext(ctx, &out, "SELECT pull_request_id, pull_request_name, author_id, status, created_at, merged_at FROM pull_requests WHERE pull_request_id=$1", pullRequestID); err != nil {
		return out, err
	}
	var revs []string
	if err := tx.SelectContext(ctx, &revs, "SELECT user_id FROM pr_reviewers WHERE pull_request_id=$1 ORDER BY user_id", pullRequestID); err != nil {
		return out, err
	}
	out.AssignedReviewers = revs

	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

func (r *PostgresRepo) ReassignReviewer(ctx context.Context, pullRequestID, oldUserID string) (string, pr.PullRequest, error) {
	var out pr.PullRequest
	var newUser string

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", out, err
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	err = tx.GetContext(ctx, &status, "SELECT status FROM pull_requests WHERE pull_request_id=$1 FOR UPDATE", pullRequestID)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", out, domainerrors.ErrNotFound
		}
		return "", out, err
	}
	if status == string(pr.StatusMerged) {
		return "", out, domainerrors.ErrPRMerged
	}

	var cnt int
	if err := tx.GetContext(ctx, &cnt, "SELECT count(1) FROM pr_reviewers WHERE pull_request_id=$1 AND user_id=$2", pullRequestID, oldUserID); err != nil {
		return "", out, err
	}
	if cnt == 0 {
		return "", out, domainerrors.ErrNotAssigned
	}

	var teamName string
	if err := tx.GetContext(ctx, &teamName, "SELECT team_name FROM users WHERE user_id=$1", oldUserID); err != nil {
		if err == sql.ErrNoRows {
			return "", out, domainerrors.ErrNotFound
		}
		return "", out, err
	}

	var assigned []string
	if err := tx.SelectContext(ctx, &assigned, "SELECT user_id FROM pr_reviewers WHERE pull_request_id=$1", pullRequestID); err != nil {
		return "", out, err
	}
	assignedMap := make(map[string]struct{}, len(assigned))
	for _, a := range assigned {
		assignedMap[a] = struct{}{}
	}

	var candidates []string
	if err := tx.SelectContext(ctx, &candidates, "SELECT user_id FROM users WHERE team_name=$1 AND is_active=true", teamName); err != nil {
		return "", out, err
	}

	filtered := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if c == oldUserID {
			continue
		}
		if _, ok := assignedMap[c]; ok {
			continue
		}
		filtered = append(filtered, c)
	}

	if len(filtered) == 0 {
		return "", out, domainerrors.ErrNoCandidate
	}

	newUser = pickN(filtered, 1)[0]

	if _, err := tx.ExecContext(ctx, "DELETE FROM pr_reviewers WHERE pull_request_id=$1 AND user_id=$2", pullRequestID, oldUserID); err != nil {
		return "", out, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO pr_reviewers(pull_request_id, user_id) VALUES($1,$2)", pullRequestID, newUser); err != nil {
		return "", out, err
	}

	if err := tx.GetContext(ctx, &out, "SELECT pull_request_id, pull_request_name, author_id, status, created_at, merged_at FROM pull_requests WHERE pull_request_id=$1", pullRequestID); err != nil {
		return "", out, err
	}
	var revs []string
	if err := tx.SelectContext(ctx, &revs, "SELECT user_id FROM pr_reviewers WHERE pull_request_id=$1 ORDER BY user_id", pullRequestID); err != nil {
		return "", out, err
	}
	out.AssignedReviewers = revs

	if err := tx.Commit(); err != nil {
		return "", out, err
	}
	return newUser, out, nil
}

func (r *PostgresRepo) GetPRsByReviewer(ctx context.Context, userID string) ([]pr.PullRequestShort, error) {
	var rows []pr.PullRequestShort
	query := `
SELECT pr.pull_request_id, pr.pull_request_name, pr.author_id, pr.status
FROM pull_requests pr
JOIN pr_reviewers rr ON rr.pull_request_id = pr.pull_request_id
WHERE rr.user_id = $1
ORDER BY pr.created_at DESC
`
	if err := r.db.SelectContext(ctx, &rows, query, userID); err != nil {
		if err == sql.ErrNoRows {
			return []pr.PullRequestShort{}, nil
		}
		return nil, err
	}
	return rows, nil
}

func (r *PostgresRepo) GetStats(ctx context.Context) (pr.Stats, error) {
	var out pr.Stats
	out.AssignmentsByUser = make(map[string]int)

	rows, err := r.db.QueryxContext(ctx, "SELECT user_id, count(1) FROM pr_reviewers GROUP BY user_id")
	if err != nil {
		return out, err
	}
	defer rows.Close()

	for rows.Next() {
		var uid string
		var cnt int
		if err := rows.Scan(&uid, &cnt); err != nil {
			return out, err
		}
		out.AssignmentsByUser[uid] = cnt
	}

	if err := r.db.GetContext(ctx, &out.TotalPRs, "SELECT count(1) FROM pull_requests"); err != nil {
		return out, err
	}
	if err := r.db.GetContext(ctx, &out.OpenPRs, "SELECT count(1) FROM pull_requests WHERE status=$1", string(pr.StatusOpen)); err != nil {
		return out, err
	}
	if err := r.db.GetContext(ctx, &out.MergedPRs, "SELECT count(1) FROM pull_requests WHERE status=$1", string(pr.StatusMerged)); err != nil {
		return out, err
	}

	return out, nil
}

func pickN(src []string, n int) []string {
	if len(src) == 0 || n <= 0 {
		return nil
	}
	if len(src) <= n {
		out := make([]string, len(src))
		copy(out, src)
		rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
		return out
	}
	perm := rand.Perm(len(src))[:n]
	out := make([]string, 0, n)
	for _, idx := range perm {
		out = append(out, src[idx])
	}
	return out
}
