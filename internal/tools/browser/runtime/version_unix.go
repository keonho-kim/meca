//go:build !windows

// Purpose: Validate the reported Chrome version from bounded CLI output.
// Pattern: Build-selected platform adapter.
// Usage: Managed browser installation verifies before publishing.
// Related: internal/tools/browser/runtime/managed.go.
package runtime

import (
	"context"
	"os/exec"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func verifyChrome(ctx context.Context, path, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path, "--version")
	command.WaitDelay = 2 * time.Second
	output := &versionOutput{}
	command.Stdout, command.Stderr = output, output
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if dependency := MissingLibrary(output.body); dependency != nil {
			return dependency
		}
		return err
	}
	if output.exceeded {
		return fault.Errorf(diag.BrowserStableVerification)
	}
	for _, field := range strings.Fields(string(output.body)) {
		if field == version {
			return nil
		}
	}
	return fault.Errorf(diag.BrowserStableVerification)
}

type versionOutput struct {
	body     []byte
	exceeded bool
}

func (v *versionOutput) Write(p []byte) (int, error) {
	if len(p) > 4096-len(v.body) {
		v.exceeded = true
		return 0, fault.Errorf(diag.BrowserLimit)
	}
	v.body = append(v.body, p...)
	return len(p), nil
}
