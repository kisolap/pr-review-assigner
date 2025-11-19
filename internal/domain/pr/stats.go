package pr

type Stats struct {
	AssignmentsByUser map[string]int `json:"assignments_by_user"`
	TotalPRs          int            `json:"total_prs"`
	OpenPRs           int            `json:"open_prs"`
	MergedPRs         int            `json:"merged_prs"`
}
