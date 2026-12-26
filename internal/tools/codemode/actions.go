// Purpose: Map one public action to one existing operation and its typed arguments.
// Pattern: Shared projection for the catalog, compiler, VM and call diagnostics.
// Usage: Native operations and app tools share the action selector. Apps own their nested arguments.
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
	"read_team_messages": {"team", "messages", ""},
	"discuss":            {"team", "discuss", ""},
}

// NativeAction returns the routing entry for a built-in operation.
func NativeAction(name string) Action { return actions[name] }

func route(d *tool.Definition) Action {
	if d.Native {
		return NativeAction(d.Name)
	}
	return Action{Group: "app", Verb: d.Name}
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
	if a.Group == "app" {
		var out strings.Builder
		out.WriteString("tools.app({action:")
		writeLiteral(&out, a.Verb)
		out.WriteString(",args:{...}})")
		return out.String()
	}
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
	if !d.Native {
		out.WriteString("ToolResult<Record<string,unknown>>")
	} else if d.ResultType == "" {
		out.WriteString("unknown")
	} else {
		writeReturnType(out, d)
	}
}

func (a Action) arguments(out catalogWriter, d tool.Definition) {
	switch {
	case !d.Native:
		out.WriteString(`{action:`)
		writeLiteral(out, d.Name)
		out.WriteString(";args")
		if optionalFields(d.Parameters) {
			out.WriteByte('?')
		}
		out.WriteByte(':')
		if len(d.Parameters) == 0 {
			out.WriteString("Record<string,never>")
		} else {
			writeFields(out, d.Parameters, false)
		}
		out.WriteByte('}')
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
	out.WriteString("/** ")
	switch name {
	case "app":
		out.WriteString("Use the registered tool name as action. Pass its original fields inside args.")
	case "io":
		if has("list_directory") {
			out.WriteString(`const {value}=await tools.io({action:"list"}); return value.entries; `)
		}
		if has("read_file") {
			out.WriteString("Read returns value.path and value.text. Lines are 1-based or startLine:-N for the tail. ")
		}
		if has("patch_file") {
			out.WriteString(`Prefer full lines with diff:"@@\n context\n-old\n+new" (space keeps, - removes, + adds). Use "@@ text\n-old\n+new" for one unique phrase or @@ EOF with +lines to append. Write creates parents. Write/patch give value.characters and value.lineCount.`)
		}
	case "command":
		if has("execute_command") {
			out.WriteString(`const {value}=await tools.command({action:"run",command:"pwd"}); return value.stdout; Check value.exitCode and value.stderr. Use background for overlap and service for temporary servers without workspace writes. Keep only on request.`)
		}
	case "skill":
		out.WriteString("Omit query to list. Load by id or ./path for the next decision. Read references by relative path.")
	case "web":
		if has(tool.WebFetch) {
			out.WriteString("Fetch documents directly. ")
		}
		if has(tool.BrowserAction) {
			out.WriteString("Open interactive pages and inspect before interacting.")
		}
	case "swarm":
		if has("delegate") {
			out.WriteString("Independent tasks in one delegate call run concurrently and join automatically. Omit team for Single or choose 2+ peers. ")
			if hasReportDependency(tools) {
				out.WriteString("after and afterReport use 1-based positions for completion and evidence. ")
			}
		}
		if has("resume_task") {
			out.WriteString("Resume by task number to continue in the same session. ")
		}
		if has("swarm_wait") {
			out.WriteString("wait ends the script for an early result.")
		}
		if has("stop") {
			out.WriteString(" stop ends the script.")
		}
	case "team":
		out.WriteString(`messages: unread by default, sequence or thread to open, index for older IDs. Public discuss: to mentions, forward by number. Edits reserve paths. Wait by name for a dependency. A running command can block suspension.`)
	}
	out.WriteString(" */\n")
}

func (a Action) options(d *tool.Definition) []string {
	if a.Verb != "" {
		if d.Native && d.Name == "wait_command" {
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
	if !d.Native {
		return d.Name + " "
	}
	if a.Group == "" {
		return ""
	}
	return d.Name + " " + strings.Join(a.options(d), " ") + " "
}
