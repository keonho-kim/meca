// Purpose: Translate authored interface labels and format localized message arguments.
// Pattern: Public presentation API over immutable catalogs and x/text printers.
// Usage: Presenters pass canonical message keys while literal content bypasses translation.
// Related: internal/locale/catalog.go, internal/locale/language.go.
package locale

import "fmt"

// Text reads immutable literal messages without allocating on the render path.
// User/model content, paths, protocol identifiers and command output stay literal.
func (l Language) Text(key string) string {
	if text, ok := l.catalog().text[key]; ok {
		return text
	}
	return key
}

// Format applies CLDR plurals and numeric formatting to application-authored formats.
func (l Language) Format(key string, args ...any) string {
	resources := l.catalog()
	if format, exists := resources.textFormats[key]; exists {
		return fmt.Sprintf(format, args...)
	}
	return resources.printer.Sprintf(key, args...)
}
