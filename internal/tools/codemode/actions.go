// Purpose: Map one public action to one existing operation and its typed arguments.
// Pattern: Shared projection for the catalog, compiler, VM and call diagnostics.
// Usage: Native operations and app tools share the action selector. Apps own their nested arguments.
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
	"search_project":     {"io", "search", ""},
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
	case a.Verb == "":
		out.WriteString(d.ArgumentType)
	case d.ArgumentType != "":
		out.WriteString(`{action:"` + a.Verb + `"}&(` + d.ArgumentType + ")")
	default:
		out.WriteString(`{action:`)
		for i, option := range a.options(&d) {
			if i != 0 {
				out.WriteByte('|')
			}
			writeLiteral(out, option)
		}
		for _, p := range d.Parameters {
			// The command bridge translates the public mode to service and
			// wait_seconds. Neither private switch is part of the script API.
			if p.Name == "wait_seconds" && a.Group == "command" {
				continue
			}
			if p.Name == "service" && d.Name == "execute_command" {
				out.WriteString(`,mode?:"background"|"service"`)
				continue
			}
			out.WriteByte(',')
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
	if name == "swarm" {
		// The scheduler describes actions as their availability changes.
		return
	}
	find := func(operation string) *tool.Definition {
		for i := range tools {
			if tools[i].Native && tools[i].Name == operation {
				return &tools[i]
			}
		}
		return nil
	}
	has := func(operation string) bool { return find(operation) != nil }
	out.WriteString("/** ")
	switch name {
	case "app":
		out.WriteString("Use the registered tool name as action. Pass its original fields inside args.")
	case "io":
		if has("search_project") {
			out.WriteString(`Search literal text (case-sensitive) or syntax with language. const {value}=await tools.io({action:"search",query:"render($$$ARGS)",language:"ts"}); return {matches:value.entries.length,truncated:value.truncated}; Entries have path, line, text. `)
		}
		if has("read_file") {
			out.WriteString("Read one UTF-8 file. Lines start at 1, startLine:-N reads the tail. ")
		}
		if has("list_directory") {
			out.WriteString("List one directory. Entries have name and directory. ")
		}
		if has("patch_file") {
			out.WriteString(`Patch diff:"@@\n context\n-old\n+new" for lines, "@@ text\n-old\n+new" for one phrase, @@ EOF to append. Write creates parents.`)
		}
	case "command":
		if d := find("execute_command"); d != nil {
			writeExample(out, d)
			out.WriteString(d.Description)
		}
	case "skill":
		out.WriteString("Search without query to list. Load by id or ./path for the next decision.")
	case "web":
		if has(tool.WebFetch) {
			out.WriteString("Fetch documents directly.")
		}
		if has(tool.BrowserAction) {
			out.WriteString(" Inspect interactive pages before acting.")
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
