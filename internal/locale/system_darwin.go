//go:build darwin

// Purpose: Read the ordered macOS language list only when terminal locale variables are absent.
// Pattern: Native settings adapter.
// Usage: Resolve invokes this bounded read-only fallback during startup.
// Related: internal/locale/system.go.
package locale

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func nativeLanguage(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	var names []string
	for _, line := range strings.Split(string(output), "\n") {
		name := strings.Trim(strings.TrimSpace(line), "\"(), ")
		if name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ":")
}
