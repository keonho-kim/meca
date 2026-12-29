// Purpose: Name public actions and fields for execution, stored history and recovery hints.
// Pattern: Immutable mapping from durable operation names to script actions.
// Usage: A Definition selects a route. Only active definitions confer access.
// Related: internal/tools/codemode/actions.go, internal/agent/tool/schema.go.
package tool

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Action maps the public id field to the operation-specific key when necessary.
type Action struct {
	Group, Verb, idField string
}

var actions = map[string]Action{
	"search_project":     {"io", "search", ""},
	"read_file":          {"io", "read", ""},
	"list_directory":     {"io", "list", ""},
	"write_file":         {"io", "write", ""},
	"patch_file":         {"io", "patch", ""},
	"create_directory":   {"io", "mkdir", ""},
	"view_image":         {"io", "image", ""},
	"execute_command":    {"command", "run", ""},
	WebFetch:             {"web", "fetch", ""},
	"resume_task":        {"swarm", "resume", ""},
	"delegate":           {"swarm", "delegate", ""},
	"swarm_wait":         {"swarm", "wait", ""},
	"stop":               {"swarm", "stop", ""},
	"search_skills":      {"skill", "search", ""},
	"load_skill":         {"skill", "load", "skill"},
	"read_skill_file":    {"skill", "read", ""},
	"list_command_runs":  {"command", "list", ""},
	"wait_command":       {"command", "wait", "command_id"},
	"cancel_command":     {"command", "stop", "command_id"},
	"keep_command":       {"command", "keep", "command_id"},
	BrowserAction:        {"web", "", ""},
	BrowserInspect:       {"web", "", ""},
	"set_work":           {"team", "claim", ""},
	"finish_work":        {"team", "finish", ""},
	"wait":               {"team", "wait", ""},
	"add_team_member":    {"team", "invite", ""},
	"list_team_members":  {"team", "members", ""},
	"read_team_messages": {"team", "messages", ""},
	"discuss":            {"team", "discuss", ""},
}

// NativeAction returns the routing entry for a built-in operation.
func NativeAction(name string) Action { return actions[name] }

// NativeActions visits the known journal mappings without exposing the map.
func NativeActions(yield func(string, Action) bool) {
	for name, a := range actions {
		if !yield(name, a) {
			return
		}
	}
}

// Action preserves registered app names and their original field spelling.
func (d *Definition) Action() Action {
	if d.Native {
		return NativeAction(d.Name)
	}
	return Action{Group: "app", Verb: d.Name}
}

// NativeCall formats a static example or recovery hint for an action.
// Callers supply trusted field expressions, never user content.
func NativeCall(name, fields string) string {
	a := NativeAction(name)
	if a.Verb == "" {
		return ""
	}
	if fields != "" {
		fields = ", " + fields
	}
	return "tools." + a.Group + `({action:"` + a.Verb + `"` + fields + "})"
}

// PublicField maps native arguments to the spelling used by callers.
// An empty name marks an internal control with no public argument.
func (a Action) PublicField(key string) string {
	if a.Group == "app" {
		return key
	}
	if a.Group == "command" {
		switch key {
		case "wait_seconds":
			return ""
		case "service":
			return "mode"
		}
	}
	if a.Group == "web" && key == "view" {
		return "action"
	}
	if a.Verb == "discuss" && key == "mentions" {
		return "to"
	}
	if a.idField != "" && key == a.idField {
		return "id"
	}
	return PublicKey(key)
}

// PublicKey converts native record keys to script properties.
func PublicKey(key string) string {
	if key == "member_name" {
		return "name"
	}
	first, rest, ok := strings.Cut(key, "_")
	if !ok {
		return key
	}
	var out strings.Builder
	out.Grow(len(key))
	out.WriteString(first)
	for word := range strings.SplitSeq(rest, "_") {
		if word == "" {
			continue
		}
		r, n := utf8.DecodeRuneInString(word)
		out.WriteRune(unicode.ToUpper(r))
		out.WriteString(word[n:])
	}
	return out.String()
}
