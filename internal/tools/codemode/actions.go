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

// IsSwarmControl identifies operations serialized by the parent scheduler.
func IsSwarmControl(name string) bool { return actions[name].Group == "swarm" }

var actions = map[string]Action{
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
	tool.BrowserAction:   {"browser", "", ""},
	tool.BrowserInspect:  {"browser", "", ""},
	"set_work":           {"work", "claim", ""},
	"finish_work":        {"work", "finish", ""},
	"wait":               {"work", "wait", ""},
	"add_team_member":    {"team", "invite", ""},
	"list_team_members":  {"team", "members", ""},
	"read_team_messages": {"history", "list", ""},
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
	if a.Verb == "discuss" && key == "mentions" {
		return "to"
	}
	if a.IDField != "" && key == a.IDField {
		return "id"
	}
	return publicKey(key)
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
	a.arguments(out, d)
	out.WriteString("):Promise<")
	if d.ResultType == "" {
		out.WriteString("unknown")
	} else {
		writeReturnType(out, &d)
	}
	out.WriteString(">;\n")
}

func (a Action) arguments(out catalogWriter, d tool.Definition) {
	switch {
	case d.Name == "read_team_messages":
		out.WriteString(`{action:"list";source:"messages";cursor?:string}`)
	case d.Name == "discuss":
		out.WriteString(`{action:"discuss";message:string;to?:string|string[];replyTo?:number}`)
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
			if name := itemType(d, p); name != "" {
				out.WriteString("readonly " + name + "[]")
			} else {
				writeParameterType(out, p)
			}
		}
		out.WriteByte('}')
	}
}

func groupHelp(out catalogWriter, name string) {
	out.WriteString("/** " + resultBinding + "tools." + name + "(args) — ")
	switch name {
	case "command":
		out.WriteString("Use status to inspect value.state, wait for finite work, keep only on request.")
	case "skill":
		out.WriteString("Search by query or omit it to list value.entries. Load by id or ./path returns value.id and value.name. Instructions reach the next decision. Read a reference by id and relative path for value.text.")
	case "browser":
		out.WriteString("One managed page. Open a URL or project HTML path. Inspect with snapshot, text, screenshot or errors.")
	case "swarm":
		out.WriteString("Set team to the starting peer count (at least 2). Omit for Single. Use after for completion or afterReport for a needed intermediate result (earlier 1-based position in this batch). MECA tells the producer to use report with the recipient task number. Only parents instruct. Wait requests early completion. Wait and stop end the script.")
	case "team":
		out.WriteString("Members are in value.entries. Discuss publicly. Use to for mentions and replyTo for replies. Invite only for uncovered work.")
	case "work":
		out.WriteString("File changes reserve one path automatically. Claim your full scope for handoffs or shell outputs. Proceed if status is acquired. On conflict check value.owner. Wait alone by path, member or workRef (one only).")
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
