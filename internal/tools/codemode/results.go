// Purpose: Expose committed facts through the same status/value contract for live calls and history.
// Pattern: Native result projection with opaque external payloads.
// Usage: Convert once before delivering a result to the worker or showing it automatically.
// Related: internal/agent/run/code_result.go, internal/agent/recall/window.go.
package codemode

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

// ToolResult binds the operation outcome separately from the state of its subject.
type ToolResult[T any] struct {
	Status string `json:"status"`
	Value  T      `json:"value"`
}

func OK[T any](v T) ToolResult[T] { return ToolResult[T]{Status: "ok", Value: v} }

const okPrefix = `{"status":"ok","value":`

// Foreign keys belong to the host or MCP server. Never rewrite them recursively.
func ExternalOutput(raw json.RawMessage) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	prefix, suffix := okPrefix, "}"
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	switch raw[0] {
	case '{':
	case '[':
		prefix += `{"entries":`
		suffix += "}"
	default:
		prefix += `{"data":`
		suffix += "}"
	}
	b := make([]byte, 0, len(prefix)+len(raw)+len(suffix))
	b = append(b, prefix...)
	b = append(b, raw...)
	return append(b, suffix...)
}

// ModelOutput borrows existing encoded fields. Long text and command streams
// are never decoded into temporary Go strings just to rename their keys.
func ModelOutput(name string, raw json.RawMessage) (json.RawMessage, error) {
	return modelOutput(name, raw, false)
}

func SavedOutput(name string, raw json.RawMessage) (json.RawMessage, error) {
	// Journals may contain file changes committed under the previous API.
	if name == "edit_file" || name == "append_file" {
		name = "patch_file"
	}
	return modelOutput(name, raw, true)
}

func modelOutput(name string, raw json.RawMessage, saved bool) (json.RawMessage, error) {
	switch name {
	case "mcp":
		return ExternalOutput(raw), nil
	case "delegate", "resume_task":
		return assignmentResults(raw)
	case "list_command_runs":
		return processResults(raw)
	case "load_skill":
		// Keep instruction bodies in the journal and active context, including on history reads.
		var guide struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &guide); err != nil {
			return nil, err
		}
		return json.Marshal(OK(guide))
	case "", "view_image", "read_file", "list_directory", "read_skill_file", "search_skills",
		"write_file", "patch_file", "create_directory", "keep_command", "wait_command", "execute_command", "cancel_command",
		"add_team_member", "list_team_members", "read_team_messages", "set_work", "finish_work", "wait", "discuss",
		tool.Desktop, tool.BrowserAction, tool.BrowserInspect, tool.WebFetch:
	default:
		return ExternalOutput(raw), nil
	}
	if len(raw) == 0 || raw[0] != '{' {
		return ExternalOutput(raw), nil
	}
	return projectFields(name, raw, saved)
}

// projectFields visits one key at a time. The decoder's raw value stays valid
// until its next read, so the caller must append it before advancing.
func projectFields(name string, raw []byte, saved bool) ([]byte, error) {
	d := jsontext.NewDecoder(bytes.NewBuffer(raw))
	if _, err := d.ReadToken(); err != nil {
		return nil, err
	}
	size := len(raw) + 64
	mutation := tool.FileMutation(name)
	if mutation {
		// The journal may carry thousands of line spans. Size the model
		// buffer for a receipt, growing only if the actual path needs it.
		size = min(size, tool.InlineEvidenceBytes)
	}
	out := make([]byte, 0, size)
	out = append(out, `{"value":{`...)
	start := len(out)
	status := "ok"
	var exit []byte
	var running bool
	for d.PeekKind() != '}' {
		key, err := d.ReadToken()
		if err != nil {
			return nil, err
		}
		field := key.String()
		v, err := d.ReadValue()
		if err != nil {
			return nil, err
		}
		if field == "status" || field == "Status" {
			if name == "execute_command" || name == "wait_command" || name == "cancel_command" || name == "keep_command" {
				field = "state"
				if string(v) == `"finalizing"` {
					v = []byte(`"running"`)
				}
				running = string(v) == `"running"` || string(v) == `"waiting"`
			} else {
				if err = json.Unmarshal(v, &status); err != nil {
					return nil, err
				}
				continue
			}
		}
		switch name {
		case "write_file", "patch_file":
			switch field {
			case "line_count":
				field = "lineCount"
			case "path", "changed", "characters":
			default:
				continue
			}
		case "create_directory":
			if field != "changed" && field != "path" {
				continue
			}
		case "execute_command", "wait_command", "cancel_command", "keep_command":
			switch field {
			case "command_id", "id":
				field = "id"
			case "ExitCode", "exit_code":
				exit = append(exit[:0], v...)
				continue
			case "state", "blocking", "kept", "output_unavailable", "output_pending", "stdout", "stderr", "started", "truncated", "stdout_path", "stderr_path":
			case "Stdout", "Stderr", "Started", "Truncated", "StdoutPath", "StderrPath":
				field = lowerFirst(field)
			default:
				continue
			}
			if (field == "stdoutPath" || field == "stderrPath" || field == "stdout_path" || field == "stderr_path") && string(v) == `""` {
				continue
			}
		}
		switch field {
		case "content":
			field = "text"
		case "items":
			field = "entries"
			if string(v) == "null" {
				v = []byte("[]")
			}
		case "member_name":
			field = "name"
		case "next_cursor":
			if string(v) == `""` {
				continue
			}
			if saved {
				field = "truncated"
				v = []byte("true")
			}
		case "Path", "Format", "Width", "Height", "Representative":
			field = lowerFirst(field)
		case "MIME":
			field = "mediaType"
		case "SizeBytes":
			continue
		}
		if len(out) > start {
			out = append(out, ',')
		}
		out, err = jsontext.AppendQuote(out, tool.PublicKey(field))
		if err != nil {
			return nil, err
		}
		out = append(out, ':')
		if name == "list_team_members" || (saved && name == "read_team_messages") || field == "domains" || name == "search_skills" {
			out, err = appendPublic(out, v)
			if err != nil {
				return nil, err
			}
		} else {
			out = append(out, v...)
		}
	}
	if _, err := d.ReadToken(); err != nil {
		return nil, err
	}
	if !running && len(exit) > 0 {
		if len(out) > start {
			out = append(out, ',')
		}
		out = append(out, `"exitCode":`...)
		out = append(out, exit...)
	}
	out = append(out, `},"status":`...)
	out, err := jsontext.AppendQuote(out, status)
	if err != nil {
		return nil, err
	}
	return append(out, '}'), nil
}

func lowerFirst(field string) string { return strings.ToLower(field[:1]) + field[1:] }

// Only MECA-owned nested records pass here. Dynamic application data keeps its keys.
func appendPublic(dst []byte, raw []byte) ([]byte, error) {
	if len(raw) == 0 || raw[0] != '{' && raw[0] != '[' {
		return append(dst, raw...), nil
	}
	d := jsontext.NewDecoder(bytes.NewBuffer(raw))
	enc := bytes.NewBuffer(dst)
	e := jsontext.NewEncoder(enc)
	for d.PeekKind() != 0 {
		token, err := d.ReadToken()
		if err != nil {
			return nil, err
		}
		if token.Kind() == '"' && d.StackDepth() > 0 {
			kind, n := d.StackIndex(d.StackDepth())
			if kind == '{' && n%2 == 1 {
				key := token.String()
				if key == "member_name" {
					key = "name"
				}
				token = jsontext.String(tool.PublicKey(key))
			}
		}
		if err = e.WriteToken(token); err != nil {
			return nil, err
		}
	}
	return bytes.TrimSuffix(enc.Bytes(), []byte("\n")), nil
}
