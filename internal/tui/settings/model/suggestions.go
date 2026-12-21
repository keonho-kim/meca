// Purpose: Select recommendations or match model IDs and display names in catalog order.
// Pattern: Local search over a settings draft.
// Usage: Model input refreshes suggestions from the current connection's discovered IDs.
// Related: internal/tui/session/model_form_keys.go.
package model

import (
	"strings"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/searchmatch"
)

type Candidate struct {
	Listing *connection.ModelListing
	search  string
}

func NewCandidate(id string, listing *connection.ModelListing) Candidate {
	return Candidate{Listing: listing, search: strings.ToLower(id + " " + listing.Name)}
}

func (f *Form) suggestions(query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	matches := f.Hints[:0]
	for _, model := range f.Models {
		candidate, ok := f.Candidates[model]
		if len(words) == 0 {
			if !ok || candidate.Listing.Recommended {
				matches = append(matches, model)
			}
			continue
		}
		id := candidate.search
		if !ok {
			id = strings.ToLower(model)
		}
		matched := true
		for _, word := range words {
			if !strings.Contains(id, word) {
				matched = false
				break
			}
		}
		if matched {
			matches = append(matches, model)
		}
	}
	if len(matches) == 0 && len(words) == 1 {
		for _, model := range f.Models {
			if searchmatch.Subsequence(query, model) {
				matches = append(matches, model)
			}
		}
	}
	return matches
}
