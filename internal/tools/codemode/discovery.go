// Purpose: Project short catalog entries and resolve exact help from the current executable definitions.
// Pattern: Read-only request-local lookup.
// Usage: Code Mode installs tools.catalog without admitting host operations.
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
	return len(d.Description) <= 256 && len(d.Parameters) <= 4
}

func writeSearchFields(out *strings.Builder, fields []tool.Parameter) {
	for _, field := range fields {
		out.WriteString(field.Name)
		out.WriteByte(' ')
		out.WriteString(field.Description)
		out.WriteByte(' ')
		if len(field.Fields) != 0 {
			writeSearchFields(out, field.Fields)
		}
	}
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
	var channelText string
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
			return catalogText(hostTypes), nil
		}
		q = lookupName(q)
		if args[0] == "describe" {
			if q == "catalog" || q == "history" && shared.hasHistory() || q == "swarm" && shared != 0 || slices.ContainsFunc(defs, func(d tool.Definition) bool { return primary(&d) == q }) {
				var count catalogCount
				writeSurface(&count, defs, shared, q)
				if count > MaxResultBytes {
					return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool description")
				}
				var b strings.Builder
				b.Grow(int(count))
				writeSurface(&b, defs, shared, q)
				return catalogText(b.String()), nil
			}
			return nil, fault.New(diag.InvalidArgument, diag.CodeUnknownTool, q)
		}
		if searchText == nil {
			if shared != 0 {
				var text strings.Builder
				text.WriteString(shared.declarations())
				shared.writeChannel(&text, qualifiedCall)
				channelText = strings.ToLower(text.String())
			}
			searchText = make([]string, len(defs))
			params = make([]string, len(defs))
			for i, d := range defs {
				searchText[i] = strings.ToLower(d.Description)
				var text strings.Builder
				text.WriteString(route(&d).searchKeys(&d))
				writeSearchFields(&text, d.Parameters)
				params[i] = strings.ToLower(text.String())
			}
		}
		limit := len(defs) + 1 // Catalog is always available.
		if shared.hasHistory() {
			limit++
		}
		if shared != 0 {
			limit++
		}
		query := searchmatch.NewToolQuery[string](q, limit)
		for i := range defs {
			f := primary(&defs[i])
			query.Consider(f, f, searchText[i], params[i])
		}
		query.Consider("catalog", "catalog", "discover tools and signatures", "search describe query path runtime")
		if shared.hasHistory() {
			query.Consider("history", "history", strings.ToLower(historyHelp), "list read query author ref sources saved_outputs")
		}
		if shared != 0 {
			query.Consider("swarm", "swarm", channelText, "")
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
