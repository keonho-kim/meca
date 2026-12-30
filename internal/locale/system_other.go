//go:build !windows && !darwin

// Purpose: Use the standard locale environment on platforms without a native fallback reader.
// Pattern: Platform adapter.
// Usage: Resolve uses this implementation outside macOS and Windows.
// Related: internal/locale/system.go.
package locale

import "context"

func nativeLanguage(context.Context) string { return "" }
