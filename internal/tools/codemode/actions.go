// Purpose: Map one public action to one existing operation and its typed arguments.
// Pattern: Shared projection for the catalog, compiler, VM and call diagnostics.
// Usage: Only native definitions participate. External tools keep their own contracts.
// Related: internal/tools/codemode/functions.go, internal/tools/codemode/runtime.go.
package codemode

import (
	"slices"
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
	"read_file":          {"io", "read", ""},
	"list_directory":     {"io", "list", ""},
	"write_file":         {"io", "write", ""},
	"patch_file":         {"io", "patch", ""},
	"create_directory":   {"io", "mkdir", ""},
	"view_image":         {"io", "image", ""},
	"execute_command":    {"command", "run", ""},
	tool.WebFetch:        {"web", "fetch", ""},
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
	tool.BrowserAction:   {"web", "", ""},
	tool.BrowserInspect:  {"web", "", ""},
	"set_work":           {"team", "claim", ""},
	"finish_work":        {"team", "finish", ""},
	"wait":               {"team", "wait", ""},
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
	writeActionResult(out, &d)
	out.WriteString(">;\n")
}

func writeActionResult(out catalogWriter, d *tool.Definition) {
	if d.ResultType == "" {
		out.WriteString("unknown")
	} else {
		writeReturnType(out, d)
	}
}

func (a Action) arguments(out catalogWriter, d tool.Definition) {
	switch {
	case d.Name == "read_team_messages":
		out.WriteString(`{action:"list";source:"messages";cursor?:string}`)
	case d.Name == "discuss":
		out.WriteString(`{action:"discuss";message:string;to?:string|string[];replyTo?:number}`)
	case d.Name == "execute_command":
		out.WriteString(`{action:"run";command:string;stdin?:string;mode?:"background"|"service"}`)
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

func groupHelp(out catalogWriter, name string, tools []tool.Definition) {
	has := func(operation string) bool {
		return slices.ContainsFunc(tools, func(d tool.Definition) bool { return d.Native && d.Name == operation })
	}
	if name == "history" {
		return
	}
	out.WriteString("/** ")
	switch name {
	case "io":
		out.WriteString("One path. Read 1-based lines via value.text. ")
		if has("patch_file") {
			out.WriteString(`Write new files. For existing files use tools.io({action:"patch",path,diff}) with unique full-line hunks @@\n-old\n+new in file order. Prefix EVERY line (- removed, + added, space unchanged). Append with @@ EOF\n+line.`)
		}
	case "command":
		out.WriteString("Run programs, builds and tests. Check value.exitCode, stdout and stderr. Use background for finite jobs or service for temporary servers without workspace writes. Keep only on request.")
	case "skill":
		out.WriteString("Search by query or omit it to list value.entries. Load by id or ./path returns value.id and value.name. Instructions reach the next decision. Read a reference by id and relative path for value.text.")
	case "web":
		if has(tool.WebFetch) {
			out.WriteString("Fetch documents directly. ")
		}
		if has(tool.BrowserAction) {
			out.WriteString("Open interactive pages and inspect before interacting.")
		}
	case "swarm":
		out.WriteString("Keep the returned task number for all controls, reports, handoffs and retries. Set team to the starting peer count (at least 2). Omit for Single. Use after for completion or afterReport for a needed intermediate result (earlier 1-based position in this batch). MECA tells the producer to use report with the recipient task number. Only parents instruct. Wait requests early completion. Wait and stop end the script.")
	case "team":
		out.WriteString(`Share findings via tools.team({action:"discuss",message}). Use tools.team({action:"members"}) for missing details. File changes reserve their path automatically. Finish only to release a claim early. Wait alone on a dependency.`)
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
	if a.Group != "web" {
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
