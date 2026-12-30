//go:build !darwin

// Purpose: Keep unsupported platforms independent of Apple's VM toolchain.
// Pattern: Platform adapter.
// Usage: The extension catalog omits this option outside Apple Silicon.
// Related: internal/tools/desktop/vm/contract.go.
package vm

import (
	"context"
	"os"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func Mode(string) string                     { return os.Getenv("MECA_DESKTOP") }
func Installed(string) bool                  { return false }
func Inspect(context.Context, string) Status { return Status{} }
func Install(context.Context, string) error  { return fault.Errorf(diag.DesktopUnsupported) }
func Configure(context.Context, string, string, string) error {
	return fault.Errorf(diag.DesktopUnsupported)
}
