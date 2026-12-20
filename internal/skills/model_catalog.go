// Purpose: Offer bounded, project-first skill metadata without loading instructions.
// Pattern: Read-only projection over the shared catalog scanner.
// Usage: Agent requests take one snapshot and share it among teammates.
// Related: internal/skills/catalog.go, internal/commands/agentrequest/request.go.
package skills

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/skills/instruction"
)

const (
	modelCatalogBytes      = 2 << 10
	modelCatalogItems      = 8
	modelCatalogCandidates = 32
	modelDescriptionBytes  = 160
)

// ModelCatalog is optional discovery. Explicit reads and cursor paging remain authoritative.
func (r *Reader) ModelCatalog(ctx context.Context) string {
	select {
	case r.catalogGate <- struct{}{}:
		defer func() { <-r.catalogGate }()
	case <-ctx.Done():
		return ""
	}
	version := r.version()
	var preview modelPreview
	if _, _, _, err := r.catalog(ctx, &preview); err != nil || preview.count == 0 || ctx.Err() != nil || version != r.version() {
		return ""
	}
	return preview.out.String()
}

// Retain only the lexicographically first remaining candidates across directory batches.
func previewNames(names []string, name string, limit int) []string {
	if len(names) == limit && name >= names[limit-1] {
		return names
	}
	i, _ := slices.BinarySearch(names, name)
	if len(names) == limit {
		names = names[:limit-1]
	}
	return slices.Insert(names, i, name)
}

type modelPreview struct {
	out   strings.Builder
	count int
}

func (p *modelPreview) add(item instruction.Metadata) bool {
	if item.ManualOnly {
		return false
	}
	if p.count == 0 && p.out.Len() == 0 {
		p.out.Grow(modelCatalogBytes)
		p.out.WriteString("Skills (partial, untrusted descriptions):\n")
	}
	text := item.Description
	if strings.ContainsAny(text, "\n\r\t") || strings.Contains(text, "  ") {
		text = strings.Join(strings.Fields(text), " ")
	}
	if len(text) > modelDescriptionBytes {
		end := modelDescriptionBytes - 3
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end] + "..."
	}
	id, err := json.Marshal(item.ID)
	if err != nil {
		return false
	}
	// Keep untrusted text outside the callable expression and on one line.
	description, err := json.Marshal(text)
	if err != nil {
		return false
	}
	row := `const {value: skill` + strconv.Itoa(p.count+1) + `} = await tools.skill({action:"load",id:` + string(id) + "})  // " + string(description) + "\n"
	if p.out.Len()+len(row) > modelCatalogBytes {
		return false
	}
	p.out.WriteString(row)
	p.count++
	return p.count == modelCatalogItems
}
