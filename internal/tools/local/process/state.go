// Purpose: Describe owned command status and bounded live output snapshots.
// Pattern: Immutable process projection.
// Usage: Registry wait/list results are translated by the local tool adapter.
// Related: internal/tools/local/process/registry.go, internal/tools/local/process/capture.go.
package process

import "time"

type State struct {
	Blocking          bool   `json:"-"`
	Service           bool   `json:"service,omitempty"`
	ExecutionID       string `json:"-"`
	ParentExecutionID string `json:"-"`
	BatchID           string `json:"-"`
	ID                string "json:\"command_id\""
	CallID            string "json:\"-\""
	Command           string "json:\"command\""
	Directory         string "json:\"directory\""
	Status            string "json:\"status\""
	ElapsedMillis     int64  "json:\"elapsed_millis\""
	LastOutputMillis  *int64 "json:\"last_output_millis\""
	ExitCode          int    "json:\"-\""
	Error             string "json:\"-\""
	Failure           error  `json:"-"`
}

// CallIdentity keeps the runtime execution separate from a provider's reusable call ID.
type CallIdentity struct{ CallID, ExecutionID, ParentExecutionID, BatchID string }

func (j *job) snapshot() State {
	j.mu.Lock()
	state, ended := j.state, j.finished
	j.mu.Unlock()
	select {
	case <-j.done:
	default:
		if state.Status != "waiting" && state.Status != "finalizing" {
			state.Status = "running"
		}
		state.ExitCode = -1
	}
	now := time.Now()
	if ended.IsZero() {
		ended = now
	}
	state.ElapsedMillis = ended.Sub(j.started).Milliseconds()
	var out, err time.Time
	if j.stdout != nil {
		out = j.stdout.lastOutput()
		err = j.stderr.lastOutput()
	}
	if err.After(out) {
		out = err
	}
	if !out.IsZero() {
		age := max(0, now.Sub(out).Milliseconds())
		state.LastOutputMillis = &age
	}
	return state
}
