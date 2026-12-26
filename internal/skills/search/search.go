// Purpose: Rank current skill documents by the strongest matching field for each term.
// Pattern: Streaming top-five selection with stable tie breaking.
// Usage: Readers add one guide at a time and discard Query after Results.
// Related: internal/skills/search/query.go, internal/skills/search/markdown.go.
package search

import (
	"cmp"
	"slices"
	"strings"
)

type Match struct {
	ManualOnly bool   `json:"manual_only,omitempty"`
	ID         string `json:"id"`
	Path       string `json:"path"`
	Title      string `json:"title"`
	Excerpt    string `json:"excerpt"`
}

const resultLimit = 5

type candidate struct {
	match Match
	score int
}

type Query struct {
	terms  []term
	hits   []field
	lowest field
	best   []candidate
}

func (q *Query) Add(id, path, description, text string) {
	clear(q.hits)
	q.lowest = missing
	m := Match{ID: id, Path: path}
	q.scan(&m, description, text)
	score := 0
	for _, f := range q.hits {
		if f == missing {
			return
		}
		score += int(f)
	}
	c := candidate{m, score}
	at, _ := slices.BinarySearchFunc(q.best, c, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.match.ID, b.match.ID), strings.Compare(a.match.Path, b.match.Path))
	})
	if at >= resultLimit {
		return
	}
	c.match.Title = strings.Clone(clipped(m.Title))
	c.match.Excerpt = strings.Clone(clipped(m.Excerpt))
	if len(q.best) == resultLimit {
		q.best = q.best[:resultLimit-1]
	}
	q.best = slices.Insert(q.best, at, c)
}

func (q *Query) Results() []Match {
	out := make([]Match, len(q.best))
	for i, c := range q.best {
		out[i] = c.match
	}
	return out
}
