// Purpose: Project short catalog entries and resolve exact help from the current executable definitions.
// Pattern: Read-only request-local lookup.
// Usage: Code Mode installs catalog.search and catalog.describe without admitting host operations.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/runtime.go.
package codemode

import (
	"encoding/json"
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

func writeHelp(out catalogWriter, defs []tool.Definition, name string) {
	out.WriteString(pageTypes)
	for i := range defs {
		if d := &defs[i]; d.Native && d.ResultDeclaration != "" && primary(d).name == name {
			out.WriteString(d.ResultDeclaration)
			break
		}
	}
	out.WriteString("declare const tools: {\n")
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

func lookup(defs []tool.Definition, shared bool) func([]any) (any, error) {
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
		if args[0] == "describe" && q == "runtime" {
			return hostTypes, nil
		}
		if args[0] == "describe" && (q == "history" || q == "history.search" || q == "history.read" || q == "history.list") {
			return historyHelp + "\n" + historyTypes(shared), nil
		}
		includeHistory := args[0] == "search" && strings.TrimSpace(q) != "" && !strings.HasPrefix(q, "tools.")
		q = lookupName(q)
		if args[0] == "describe" {
			for i := range defs {
				f := primary(&defs[i])
				if f.name == q {
					var count catalogCount
					writeHelp(&count, defs, q)
					if count > MaxResultBytes {
						return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool description")
					}
					var b strings.Builder
					b.Grow(int(count))
					writeHelp(&b, defs, q)
					return b.String(), nil
				}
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
		if includeHistory {
			query.Consider("", "history", strings.ToLower(historyHelp), "history.list history.search history.read saved_outputs")
		}
		unique := query.Matches[:0]
		seen := map[string]bool{}
		for _, name := range query.Matches {
			if name == "" { // The history namespace is not a tools member.
				unique = append(unique, "history")
				continue
			}
			if !seen[name] {
				unique = append(unique, Reference(name))
				seen[name] = true
			}
		}
		data, err := json.Marshal(unique)
		return string(data), err
	}
}
