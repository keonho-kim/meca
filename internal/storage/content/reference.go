// Purpose: Distinguish original JSON values from text views of the same immutable payload.
// Pattern: Explicit stored reference encoding.
// Usage: Pack, restoration and SQLite identity resolution share this single reference contract.
// Related: internal/storage/content/pack.go, internal/storage/content/restore.go, internal/storage/sqlite/prepared_payload.go.
package content

import (
	"encoding/json"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const jsonStringReference = "s:"

func Reference(id string) (physical string, quote bool) {
	return strings.CutPrefix(id, jsonStringReference)
}
func StringReference(id string) string { return jsonStringReference + id }

// ReferencePath validates the stored JSON component list. Each consumer
// decides which fields it can restore and how to handle unknown subpaths.
func ReferencePath(key string) ([]string, error) {
	var path []string
	if err := json.Unmarshal([]byte(key), &path); err != nil || len(path) == 0 {
		return nil, fault.Errorf(diag.ContentInvalidStoredPayloadPath)
	}
	return path, nil
}
