// Purpose: Locate stored message text and its immutable payload reference for bounded native history reads.
// Pattern: Selective text projection with caller-owned authenticated payload reads.
// Usage: TextPrefix reads only requested public text prefixes without hydrating private fields.
// Related: internal/storage/content/text_prefix.go, internal/storage/sqlite/text_prefix.go.
package content

import (
	"encoding/json"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// MessageText can be embedded in a larger envelope to avoid parsing it twice.
type MessageText struct {
	Content json.RawMessage `json:"content"`
}

func (message MessageText) reference(refsBody []byte) (string, error) {
	if string(refsBody) == "{}" {
		return "", nil
	}
	var refs map[string]string
	if err := json.Unmarshal(refsBody, &refs); err != nil {
		return "", err
	}
	reference := ""
	for key, id := range refs {
		path, err := ReferencePath(key)
		if err != nil {
			return "", err
		}
		if path[0] != "content" {
			continue
		}
		if len(path) != 1 || string(message.Content) != "null" || reference != "" || id == "" {
			return "", faults.Errorf(diagcatalog.ContentInvalidStoredContentPlaceholder)
		}
		reference = id
	}
	return reference, nil
}
