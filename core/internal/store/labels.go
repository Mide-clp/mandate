package store

import "context"

// MemberLabelsKey is the team setting naming members: {address: {name,
// role}}. The sample team's story writes it; a team without it shows
// "Member n".
const MemberLabelsKey = "member_labels"

// MemberLabel is a member's name and role.
type MemberLabel struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// MemberLabels reads a team's member names (empty when none are set).
func (s *Store) MemberLabels(ctx context.Context, teamID int64) map[string]MemberLabel {
	out := map[string]MemberLabel{}
	_, _, _ = s.Setting(ctx, teamID, MemberLabelsKey, &out)
	return out
}
