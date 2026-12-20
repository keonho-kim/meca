// Purpose: Key process and assignment snapshots by stable identifiers.
// Pattern: Typed record projection.
// Usage: ModelOutput and SavedOutput use these for ID-addressable results.
// Related: internal/tools/codemode/results.go.
package codemode

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

type processRow struct {
	Command  string `json:"command"`
	State    string `json:"state"`
	Kept     bool   `json:"kept,omitempty"`
	ExitCode *int   `json:"exitCode,omitempty"`
}

func processResults(raw []byte) ([]byte, error) {
	var list struct {
		Runs []tool.CommandRun `json:"runs"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	values := make(map[string]processRow, len(list.Runs))
	for _, p := range list.Runs {
		if p.Status == "finalizing" {
			p.Status = "running"
		}
		values[p.ID] = processRow{p.Command, p.Status, p.Kept, p.ExitCode}
	}
	return json.Marshal(OK(values))
}

// A delegation receipt is keyed by its stable board number. Full settlement
// records remain ordered and preserve the report and failure evidence.
func assignmentResults(raw []byte) ([]byte, error) {
	var rows []struct {
		Task  int    `json:"task"`
		Mode  string `json:"mode"`
		State string `json:"status"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	entries := make(map[int]assignmentState, len(rows))
	for _, r := range rows {
		entries[r.Task] = assignmentState{Mode: r.Mode, State: r.State}
	}
	return json.Marshal(OK(entries))
}

type assignmentState struct {
	Mode  string `json:"mode"`
	State string `json:"state"`
}
