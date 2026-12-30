// Purpose: Declare failures in embedded terminal language resources.
// Pattern: Declarative diagnostic catalog.
// Usage: Terminal catalog initialization reports invalid embedded data through these messages.
// Related: internal/locale/catalog.go, internal/diagnostics/fault/error.go.
package catalog

const (
	TerminalCatalogUnavailable Message = "embedded terminal catalog %s: %v"
	TerminalCatalogDecode      Message = "embedded terminal catalog %s: %w"
	TerminalCatalogDuplicate   Message = "invalid or duplicate terminal message: %s: %s"
	TerminalCatalogIncomplete  Message = "terminal catalog has incomplete message keys: %s"
	TerminalMessageMissing     Message = "terminal message missing: %s: %s"
	TerminalMessageCompile     Message = "terminal message %s: %w"
)
