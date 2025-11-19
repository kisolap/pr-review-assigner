package pr

import "time"

type PullRequestStatus string

const (
	StatusOpen   PullRequestStatus = "OPEN"
	StatusMerged PullRequestStatus = "MERGED"
)

type PullRequest struct {
	PullRequestID     string            `db:"pull_request_id" json:"pull_request_id"`
	PullRequestName   string            `db:"pull_request_name" json:"pull_request_name"`
	AuthorID          string            `db:"author_id" json:"author_id"`
	Status            PullRequestStatus `db:"status" json:"status"`
	AssignedReviewers []string          `json:"assigned_reviewers"`
	CreatedAt         *time.Time        `db:"created_at" json:"createdAt,omitempty"`
	MergedAt          *time.Time        `db:"merged_at" json:"mergedAt,omitempty"`
}

type PullRequestShort struct {
	PullRequestID   string            `db:"pull_request_id" json:"pull_request_id"`
	PullRequestName string            `db:"pull_request_name" json:"pull_request_name"`
	AuthorID        string            `db:"author_id" json:"author_id"`
	Status          PullRequestStatus `db:"status" json:"status"`
}
