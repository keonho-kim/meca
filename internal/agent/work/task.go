// Purpose: Identify resumable assignments independently of an inference attempt.
// Pattern: Shared value contract for the coordinator and parent journal.
// Usage: A task reopens its original child and restores its worker scope.
// Related: internal/storage/sqlite/tasks.go, internal/commands/teamrequest/resume.go.
package work

type Task struct {
	ID                                  int
	Session, Mode, Objective, Directory string
	Members                             int
	Share                               []string
}
