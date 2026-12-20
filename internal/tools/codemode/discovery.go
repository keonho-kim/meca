// Purpose: Project short catalog entries and resolve exact help from the current executable definitions.
// Pattern: Read-only request-local lookup.
// Usage: Code Mode installs catalog.search and catalog.describe without admitting host operations.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/runtime.go.
package codemode

import (
	"slices"
	"strings"
	"unicode/utf8"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/searchmatch"
)

func inlineHelp(d tool.Definition) bool {
	if !d.Native {
		return len(d.Description) <= 256 && len(d.Parameters) <= 4
	}
	return d.Name == "delegate"
}

func summary(d tool.Definition) string {
	text, _, _ := strings.Cut(d.Description, "\n")
	if d.Native && d.Name == "mcp" {
		return strings.ReplaceAll(text, "*/", "* /")
	}
	if i := strings.Index(text, ". "); i >= 0 {
		text = text[:i+1]
	}
	if len(text) > 144 {
		n := 144
		for !utf8.RuneStart(text[n]) {
			n--
		}
		text = text[:n] + "…"
	}
	return strings.ReplaceAll(text, "*/", "* /")
}

func writeHelp(out catalogWriter, defs []tool.Definition, name string, shared Role) {
	out.WriteString(pageTypes)
	// A grouped action may use types declared by another operation.
	writeDeclarations(out, defs, name)
	out.WriteString("declare const tools: {\n")
	if name == "history" {
		out.WriteString(historyAPI)
	}
	if name == "swarm" {
		out.WriteString(shared.types())
	}
	for i := range defs {
		d := &defs[i]
		f := primary(d)
		if f.name != name {
			continue
		}
		writeEntry(out, *d, f, true)
	}
	out.WriteString("};")
}

// Only strip access syntax that the catalog emits. Never evaluate a lookup.
func lookupName(value string) string {
	value = strings.TrimSpace(value)
	if name, ok := strings.CutPrefix(value, "tools."); ok {
		return name
	}
	if key, ok := strings.CutPrefix(value, `tools["`); ok {
		if name, ok := strings.CutSuffix(key, `"]`); ok {
			return name
		}
	}
	return value
}

func lookup(defs []tool.Definition, shared Role) func([]any) (any, error) {
	remaining := MaxCalls
	var searchText, params []string
	return func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fault.New(diag.InvalidArgument, diag.CodeInvalidBridge)
		}
		q, ok := args[1].(string)
		if !ok || len(q) > 256 || remaining == 0 {
			return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "catalog lookup")
		}
		remaining--
		if args[0] == "roots" {
			roots := []string{"tools", "runtime"}
			for _, d := range defs {
				if !d.Native {
					continue
				}
				switch d.Name {
				case "search_skills":
					roots = append(roots, "skills")
				case "mcp":
					roots = append(roots, "mcp")
				}
			}
			return catalogEntries(roots), nil
		}
		if args[0] == "describe" && q == "runtime" {
			return catalogText(hostTypes), nil
		}
		q = lookupName(q)
		if args[0] == "describe" {
			if q == "history" || q == "swarm" && shared != 0 || slices.ContainsFunc(defs, func(d tool.Definition) bool { return primary(&d).name == q }) {
				var count catalogCount
				writeHelp(&count, defs, q, shared)
				if count > MaxResultBytes {
					return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool description")
				}
				var b strings.Builder
				b.Grow(int(count))
				writeHelp(&b, defs, q, shared)
				return catalogText(b.String()), nil
			}
			return nil, fault.New(diag.InvalidArgument, diag.CodeUnknownTool, q)
		}
		if searchText == nil {
			searchText = make([]string, len(defs))
			params = make([]string, len(defs))
			for i, d := range defs {
				searchText[i] = strings.ToLower(d.Description)
				var text strings.Builder
				text.WriteString(route(&d).searchKeys(&d))
				for _, field := range d.Parameters {
					text.WriteString(field.Name)
					text.WriteByte(' ')
					text.WriteString(field.Description)
					text.WriteByte(' ')
				}
				params[i] = strings.ToLower(text.String())
			}
		}
		query := searchmatch.NewToolQuery[string](q, len(defs)+1)
		for i := range defs {
			f := primary(&defs[i])
			query.Consider(f.name, f.name, searchText[i], params[i])
		}
		query.Consider("history", "history", strings.ToLower(historyHelp), "list read query author ref saved_outputs")
		if shared != 0 {
			query.Consider("swarm", "swarm", shared.types(), "")
		}
		unique := query.Matches[:0]
		seen := map[string]bool{}
		for _, name := range query.Matches {
			if !seen[name] {
				unique = append(unique, Reference(name))
				seen[name] = true
			}
		}
		return catalogEntries(unique), nil
	}
}

func catalogEntries(matches []string) any {
	if matches == nil {
		matches = []string{}
	}
	return OK(struct {
		Entries []string `json:"entries"`
	}{matches})
}

func catalogText(text string) any {
	return OK(struct {
		Text string `json:"text"`
	}{text})
}
