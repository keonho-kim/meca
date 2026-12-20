// Purpose: Define immutable skill instructions and reference evidence without filesystem dependencies.
// Pattern: Feature-owned value contracts.
// Usage: The skill reader, tool outcomes and agent runtime exchange these values.
// Related: internal/skills/reader.go, internal/agent/tool/execution.go, internal/agent/run/skills.go.
package instruction

import "encoding/json"

type Metadata struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Compatibility string   `json:"compatibility,omitempty"`
	Source        string   `json:"source"`
	ManualOnly    bool     `json:"manual_only,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

type Document struct {
	Metadata
	Revision string `json:"revision"`
	Body     string `json:"body"`
}

// ModelContent keeps internal version metadata out of model instructions and tool replies.
func (d Document) ModelContent() ([]byte, error) {
	return json.Marshal(struct {
		Metadata
		Content string `json:"content"`
	}{d.Metadata, d.Body})
}

type Selector struct{ ID, Path string }

// ReferencePage is the model view of one text or image resource.
type ReferencePage struct {
	Content    string `json:"content"`
	MediaType  string `json:"media_type"`
	Binary     bool   `json:"binary,omitempty"`
	NextCursor string `json:"next_cursor"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

// ReferenceRead identifies text already returned by one native read result.
type ReferenceRead struct {
	ID, Path, Revision string
	Offset             int64
}
