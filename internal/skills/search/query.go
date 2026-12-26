// Purpose: Match technical terms, English inflections and partial metadata.
// Pattern: Query-local token matching with no vocabulary or persistent index.
// Usage: The Markdown visitor feeds one field at a time to count.
// Related: internal/skills/search/markdown.go, internal/skills/search/search.go.
package search

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/blevesearch/go-porterstemmer"
)

type term struct {
	word, stem string
	partial    bool
}

func separator(r rune) bool {
	return !(unicode.IsLetter(r) || unicode.IsNumber(r) || r == '+' || r == '#')
}

func english(s string) bool {
	if len(s) < 4 || len(s) > 48 {
		return false
	}
	for i := range len(s) {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

func stem(s string) string {
	if english(s) {
		return porterstemmer.StemString(s)
	}
	return s
}

func New(raw string) *Query {
	q := new(Query)
	seen := map[string]bool{}
	for word := range strings.FieldsFuncSeq(strings.ToLower(raw), separator) {
		if strings.Trim(word, "+#") == "" || seen[word] {
			continue
		}
		seen[word] = true
		q.terms = append(q.terms, term{word: word, stem: stem(word), partial: utf8.RuneCountInString(word) >= 4})
	}
	q.hits = make([]field, len(q.terms))
	return q
}

// An exact word in a title outranks a body match, regardless of repetition.
type field uint8

const (
	missing field = iota
	fragment
	body
	heading
	metadata
	title
)

func (t term) match(word string, where field) field {
	if strings.EqualFold(word, t.word) {
		return where
	}
	if len(word) >= 3 && len(t.word) >= 3 && strings.EqualFold(word[:2], t.word[:2]) && stem(strings.ToLower(word)) == t.stem {
		return where
	}
	if where > body && t.partial && strings.Contains(strings.ToLower(word), t.word) {
		return fragment
	}
	return missing
}

// A field can improve only terms below its strength. The first matching
// body line still supplies the excerpt even when a title matched every term.
func (q *Query) count(text string, where field, needExcerpt bool) bool {
	if q.lowest >= where && !needExcerpt {
		return false
	}
	hit := false
	for word := range strings.FieldsFuncSeq(text, separator) {
		for i, t := range q.terms {
			old := q.hits[i]
			if old >= where && (!needExcerpt || hit) {
				continue
			}
			strength := t.match(word, where)
			if strength == missing {
				continue
			}
			if strength > old {
				q.hits[i] = strength
				if old == q.lowest {
					q.lowest = slices.Min(q.hits)
				}
			}
			if q.lowest >= where {
				return true
			}
			hit = true
		}
	}
	return hit
}

// Ripgrep only selects candidates. Allow for spelling changes at the stem
// boundary, then let the same English stemmer decide which words match.
func (q *Query) Patterns() []string {
	patterns := make([]string, 0, len(q.terms))
	for _, t := range q.terms {
		p := t.word
		if english(p) {
			n := 0
			for n < len(p) && n < len(t.stem) && p[n] == t.stem[n] {
				n++
			}
			p = p[:max(3, n-1)]
		}
		patterns = append(patterns, p)
	}
	return patterns
}
