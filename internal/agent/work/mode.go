// Purpose: Represent the single execution mode of a conversation.
// Pattern: Domain value.
// Usage: Sessions persist one selection and snapshot it before a request starts.
// Related: internal/storage/sqlite/team_mode.go, internal/commands/server/execution_settings.go.
package work

type Mode uint8

const (
	Single Mode = iota
	Team
	Swarm
)

func (m Mode) String() string {
	switch m {
	case Team:
		return "Team"
	case Swarm:
		return "Swarm"
	default:
		return "Single"
	}
}

// MinimumTeamSize applies to fresh assignments and restored rosters.
const MinimumTeamSize = 2

// ChildMode returns the durable mode of a validated assignment.
func ChildMode(members int) string {
	if members >= MinimumTeamSize {
		return "team"
	}
	return "single"
}
