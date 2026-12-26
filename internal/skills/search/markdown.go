// Purpose: Score one Markdown guide without copying its body into a second representation.
// Pattern: Single-pass field visitor.
// Usage: Add weighs headings, metadata, the skill name and body separately.
// Related: internal/skills/search/search.go, internal/skills/search/query.go.
package search

import (
	"strings"
)

func clipped(s string) string {
	count := 0
	for n := range s {
		if count == 140 {
			return s[:n] + "…"
		}
		count++
	}
	return s
}

func (q *Query) scan(m *Match, description, text string) {
	_, name, _ := strings.Cut(m.ID, ":")
	q.count(name, metadata, false)
	q.count(description, metadata, false)
	q.count(strings.TrimSuffix(m.Path, ".md"), metadata, false)
	var fence, first string
	for line := range strings.SplitSeq(text, "\n") {
		if q.lowest >= heading && m.Title != "" && m.Excerpt != "" {
			return
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if fence != "" {
			if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "~~~") || strings.HasPrefix(line, "```") {
			fence = line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
			continue
		}
		// Comments can contain useful search terms, but never serve as previews.
		if strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->") {
			q.count(line, body, false)
			continue
		}
		if rest := strings.TrimLeft(line, "#"); len(rest) < len(line) && len(line)-len(rest) <= 6 && len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
			v := strings.TrimSpace(rest)
			if m.Title == "" {
				m.Title = v
				q.count(v, title, false)
			} else {
				q.count(v, heading, false)
			}
			continue
		}
		if first == "" {
			first = line
		}
		if q.count(line, body, m.Excerpt == "") && m.Excerpt == "" {
			m.Excerpt = line
		}
	}
	if m.Title == "" {
		m.Title = m.Path
	}
	if m.Excerpt == "" {
		m.Excerpt = first
	}
}
