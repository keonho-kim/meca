// Purpose: Map one public action to one existing operation and its typed arguments.
// Pattern: Shared projection for the catalog, compiler, VM and call diagnostics.
// Usage: Only native definitions participate. External tools keep their own contracts.
// Related: internal/tools/codemode/functions.go, internal/tools/codemode/runtime.go.
package codemode

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

// Action maps the public id field to the operation-specific key when necessary.
type Action struct {
	Group, Verb, IDField string
}

var actions = map[string]Action{
	"search_skills":      {"skill", "search", ""},
	"load_skill":         {"skill", "load", "skill"},
	"read_skill_file":    {"skill", "read", ""},
	"list_command_runs":  {"command", "list", ""},
	"wait_command":       {"command", "wait", "command_id"},
	"cancel_command":     {"command", "stop", "command_id"},
	"keep_command":       {"command", "keep", "command_id"},
	tool.BrowserAction:   {"browser", "", ""},
	tool.BrowserInspect:  {"browser", "", ""},
	"set_work":           {"work", "claim", ""},
	"finish_work":        {"work", "finish", ""},
	"wait":               {"work", "wait", ""},
	"add_team_member":    {"team", "invite", ""},
	"leave_team":         {"team", "leave", ""},
	"list_team_members":  {"team", "members", ""},
	"read_team_messages": {"team", "messages", ""},
	"discuss":            {"team", "discuss", ""},
}

// NativeAction returns the routing entry for a built-in operation.
func NativeAction(name string) Action { return actions[name] }

func route(d *tool.Definition) Action {
	if d.Native {
		return NativeAction(d.Name)
	}
	return Action{}
}

func (a Action) field(key string) string {
	if a.IDField != "" && key == a.IDField {
		return "id"
	}
	return key
}

func (a Action) hint() string {
	if a.Verb == "" {
		return Reference(a.Group) + "({action: ...})"
	}
	return Reference(a.Group) + `({action:"` + a.Verb + `", ...})`
}

// Method overloads preserve the exact return type for each action.
func (a Action) signature(out catalogWriter, d tool.Definition) {
	out.WriteString(a.Group)
	out.WriteString("(args:")
	switch {
	case d.Name == "wait_command":
		out.WriteString(`{action:"wait"|"status";id:string}`)
	case a.Verb == "":
		out.WriteString(d.ArgumentType)
	case d.ArgumentType != "":
		out.WriteString(`{action:"` + a.Verb + `"}&(` + d.ArgumentType + ")")
	default:
		out.WriteString(`{action:"` + a.Verb + `"`)
		for _, p := range d.Parameters {
			out.WriteByte(';')
			out.WriteString(a.field(p.Name))
			if !p.Required {
				out.WriteByte('?')
			}
			out.WriteByte(':')
			writeParameterType(out, p)
		}
		out.WriteByte('}')
	}
	out.WriteString("):Promise<")
	if d.ResultType == "" {
		out.WriteString("unknown")
	} else {
		writeReturnType(out, &d)
	}
	out.WriteString(">;\n")
}

func groupHelp(out catalogWriter, name string) {
	out.WriteString("/** tools." + name + "({action,...}) ")
	switch name {
	case "command":
		out.WriteString("Use status to inspect, wait for finite work, keep only on request.")
	case "skill":
		out.WriteString("Search by query or omit it to list. Load by id or ./path. Read by id and relative path. Use page.next() to continue.")
	case "browser":
		out.WriteString("One managed page. Open a URL or project HTML path. Inspect with snapshot, text, screenshot or errors. Use page.next() to continue.")
	case "team":
		out.WriteString("Coordinate equal peers. Discover members and messages via catalog.describe if needed.")
	case "work":
		out.WriteString("Claim paths before changes. Wait alone for a prerequisite. Finish only for early release or a blocked handoff.")
	}
	out.WriteString(" */\n")
}

func (a Action) options(d *tool.Definition) []string {
	if a.Verb != "" {
		if d.Name == "wait_command" {
			return []string{a.Verb, "status"}
		}
		return []string{a.Verb}
	}
	if a.Group != "browser" {
		return nil
	}
	for _, p := range d.Parameters {
		if p.Name == "action" {
			return p.Values
		}
		if p.Name == "view" {
			return append(p.Values[:len(p.Values):len(p.Values)], "more")
		}
	}
	return nil
}

func (a Action) searchKeys(d *tool.Definition) string {
	if a.Group == "" {
		return ""
	}
	return d.Name + " " + strings.Join(a.options(d), " ") + " "
}
