// Purpose: Project native receipts into the values available to Code Mode.
// Pattern: Typed boundary between durable execution facts and the model.
// Usage: The runner calls ModelOutput after commit, before delivery or fallback.
// Related: internal/agent/run/code_result.go, internal/tools/local/catalog/results.go.
package codemode

import (
	json "github.com/goccy/go-json"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func publicStatus(s string) string {
	if s == "finalizing" {
		return "running"
	}
	return s
}

type commandReceipt struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Exit        *int   `json:"exit_code,omitempty"`
	Stdout      string `json:"stdout"`
	Stderr      string `json:"stderr"`
	StdoutPath  string `json:"stdout_path,omitempty"`
	StderrPath  string `json:"stderr_path,omitempty"`
	Started     *bool  `json:"started,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
	Unavailable bool   `json:"output_unavailable,omitempty"`
}

type commandRow struct {
	ID       string `json:"id"`
	Command  string `json:"command"`
	Status   string `json:"status"`
	Kept     bool   `json:"kept,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
}

// ModelOutput leaves external and unrelated results untouched.
func ModelOutput(name string, raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || raw[0] != '{' {
		return raw, nil
	}
	switch name {
	case "write_file", "edit_file", "create_directory":
		var v struct {
			Path    string `json:"path"`
			Changed bool   `json:"changed"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		if v.Path == "" {
			return raw, nil
		}
		return json.Marshal(v)
	case "execute_command", "wait_command", "cancel_command":
		var v struct {
			ID                                             string `json:"command_id"`
			Status, Stdout, Stderr, StdoutPath, StderrPath string
			Started                                        *bool
			Truncated                                      bool
			ExitCode                                       *int
			Unavailable                                    bool `json:"output_unavailable"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		if v.Status == "" {
			return raw, nil
		}
		out := commandReceipt{ID: v.ID, Status: publicStatus(v.Status), Exit: v.ExitCode, Stdout: v.Stdout, Stderr: v.Stderr, Truncated: v.Truncated, Unavailable: v.Unavailable}
		out.Started = v.Started
		if v.Truncated {
			out.StdoutPath, out.StderrPath = v.StdoutPath, v.StderrPath
		}
		return json.MarshalWithOption(out, json.DisableHTMLEscape())
	case "list_command_runs":
		var v struct {
			Runs []tool.CommandRun `json:"runs"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		items := make([]commandRow, len(v.Runs))
		for i, x := range v.Runs {
			items[i] = commandRow{x.ID, x.Command, publicStatus(x.Status), x.Kept, x.ExitCode}
		}
		return json.Marshal(struct {
			Items []commandRow `json:"items"`
		}{items})
	case "keep_command":
		var v struct {
			ID     string `json:"command_id"`
			Status string
			Kept   bool
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Kept   bool   `json:"kept"`
		}{v.ID, v.Status, v.Kept})
	}
	return raw, nil
}
