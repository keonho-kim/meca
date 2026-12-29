// Purpose: Project short catalog entries and resolve exact help from the current executable definitions.
// Pattern: Read-only request-local lookup.
// Usage: Code Mode installs tools.catalog without admitting host operations.
// Related: internal/tools/codemode/catalog.go, internal/tools/codemode/runtime.go.
package codemode

import (
	"strings"
	"unicode/utf8"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/searchmatch"
)

func (a action) writeSearchFields(out *strings.Builder, fields []tool.Parameter) {
	for _, field := range fields {
		name := a.PublicField(field.Name)
		if name == "" {
			continue
		}
		out.WriteString(name)
		out.WriteByte(' ')
		out.WriteString(field.Description)
		out.WriteByte(' ')
		if len(field.Fields) != 0 {
			a.writeSearchFields(out, field.Fields)
		}
	}
}

func summary(d tool.Definition) string {
	text, _, _ := strings.Cut(d.Description, "\n")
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

func (c Catalog) available(name string) bool {
	for a := range c.actions {
		if a.name() == name {
			return true
		}
	}
	return false
}

type searchEntry struct{ name, help, fields string }

func (a action) searchable() searchEntry {
	d := a.Definition
	var fields strings.Builder
	fields.WriteString(a.searchKeys())
	help := d.Description
	if d.Native {
		if d.Detail != "" {
			help += " " + d.Detail
		}
		// Script-local actions provide just a signature. Prefer real parameter
		// names elsewhere so incidental type names cannot outrank them.
		if len(d.Parameters) == 0 {
			fields.WriteString(d.ArgumentType)
		}
	}
	a.writeSearchFields(&fields, d.Parameters)
	return searchEntry{a.name(), strings.ToLower(help), strings.ToLower(fields.String())}
}

func (c Catalog) lookup() func([]any) (any, error) {
	remaining := MaxCalls
	var search []searchEntry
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
			if c.available(q) {
				var count catalogCount
				c.writeSurface(&count, q)
				if count > MaxResultBytes {
					return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool description")
				}
				var b strings.Builder
				b.Grow(int(count))
				c.writeSurface(&b, q)
				return catalogText(b.String()), nil
			}
			return nil, fault.New(diag.InvalidArgument, diag.CodeUnknownTool, q)
		}
		if search == nil {
			search = make([]searchEntry, 0, len(c.Tools)+len(lookups)+len(c.Shared.channelActions()))
			for a := range c.actions {
				search = append(search, a.searchable())
			}
		}
		query := searchmatch.NewToolQuery[string](q, len(search))
		for _, entry := range search {
			query.Consider(entry.name, entry.name, entry.help, entry.fields)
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
