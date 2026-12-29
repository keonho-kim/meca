// Purpose: Select native Linux displays or an explicitly configured Windows worker.
// Pattern: Per-executor platform discovery without spawning a process.
// Usage: Local executors call Bind at session construction.
// Related: internal/tools/desktop/relay.go, internal/host/wsl/discovery.go.
package desktop

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/host/wsl"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func Bind(state, base string, redact func(string) string, o surface.Observer) Client {
	if path, ok := strings.CutPrefix(os.Getenv("MECA_DESKTOP"), "wsl:"); ok {
		if !wsl.Available() || !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(path), "meca.exe") {
			return nil
		}
		if f, err := os.Stat(path); err != nil || !f.Mode().IsRegular() {
			return nil
		}
		return &relay{runner: path, redact: redact, observer: o}
	}
	if s := New(state, base, redact, o); s != nil {
		return s
	}
	return nil
}
