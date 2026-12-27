// Purpose: Keep detailed workspace effects local to the dashboard and dependent workers.
// Pattern: Per-assignment reduction over committed events.
// Usage: Child completion exposes the final answer or a failure, never an operation log.
// Related: internal/commands/teamrequest/assignments.go, internal/commands/teamrequest/schedule.go.
package teamrequest

import "github.com/keonho-kim/meca/internal/agent/record"

type failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (r *report) observe(e record.Event, c *coordinator) {
	if e.Operation == nil {
		return
	}
	for _, change := range e.Operation.Changes {
		for _, path := range []string{change.Path, change.Destination} {
			if path == "" {
				continue
			}
			path = c.base.Vault.Redact(path)
			if r.seenPaths[path] {
				continue
			}
			if r.seenPaths == nil {
				r.seenPaths = make(map[string]bool)
			}
			r.seenPaths[path] = true
			r.Paths = append(r.Paths, path)
		}
	}
}
