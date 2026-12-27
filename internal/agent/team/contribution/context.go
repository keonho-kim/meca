// Purpose: Render compact current work and preserve its complete public-source references.
// Pattern: Immutable snapshot and pure bounded presentation.
// Usage: Room snapshots state under its mutex, then formats outside the shared lock.
// Related: internal/agent/team/contribution/state.go, internal/agent/team/work_context.go.
package contribution

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// These repeated-context budgets do not restrict tool inputs or stored declarations.
const pathContextBytes = 24 * 1024

// Snapshot shares frozen path arrays; replacing scopes never mutates an older snapshot.
func (s *State) Snapshot() []Scope {
	out := make([]Scope, 0, len(s.scopes))
	for _, value := range s.scopes {
		out = append(out, value)
	}
	slices.SortFunc(out, func(a, b Scope) int { return strings.Compare(a.Member, b.Member) })
	return out
}

// WriteContext renders the details of a work declaration.
func WriteContext(out interface {
	io.Writer
	io.StringWriter
	io.ByteWriter
}, value Scope) {
	out.WriteString(value.Member)
	out.WriteString(": ")
	out.WriteString(value.Summary)
	out.WriteByte('\n')
	if len(value.Domains) > 0 {
		out.WriteString("  Domains: ")
		for i, domain := range value.Domains {
			if i > 0 {
				out.WriteString(", ")
			}
			out.WriteString(domain.String())
		}
		out.WriteByte('\n')
	}
	if value.Contract != "" {
		out.WriteString("  Declared interface/behavior: ")
		out.WriteString(value.Contract)
		out.WriteByte('\n')
	}
	if value.ReplyTo > 0 {
		fmt.Fprintf(out, "  Refers to public note #%d\n", value.ReplyTo)
	}
	if len(value.Paths) == 0 {
		out.WriteString("  No paths reserved; this does not establish completion.\n")
	}
	count, _ := visiblePaths(value.Paths)
	for _, path := range value.Paths[:count] {
		out.WriteString("  ")
		out.WriteString(path)
		out.WriteByte('\n')
	}
	if count < len(value.Paths) {
		fmt.Fprintf(out, "  %d more paths; tools.team({action:\"members\"}) has the full scope.\n", len(value.Paths)-count)
	}
}

// ContextSize estimates the space needed to format this scope without building it.
func ContextSize(value Scope) int {
	_, bytes := visiblePaths(value.Paths)
	for _, domain := range value.Domains {
		bytes += len(domain.Domain) + 2
	}
	return len(value.Summary) + len(value.Contract) + len(value.Member) + bytes + 192
}

func visiblePaths(paths []string) (count, bytes int) {
	for _, path := range paths {
		if bytes+len(path)+3 > pathContextBytes {
			break
		}
		count++
		bytes += len(path) + 3
	}
	return count, bytes
}
