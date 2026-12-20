// Purpose: Resolve the pinned workerd release without a system install or network.
// Pattern: Digest-verified installation with first-use recovery.
// Usage: A fresh worker is started only after successful TypeScript compilation.
// Related: internal/nativeruntime/install.go, devtools/cmd/tsbundle/workerd.go.
package workerd

import (
	"context"
	_ "embed"
	"os"
	"os/exec"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/nativeruntime"
)

//go:embed LICENSE
var license []byte

var binary = nativeruntime.Binary{Name: "workerd", File: "workerd", Digest: digest, Compressed: compressed, Notices: map[string][]byte{"LICENSE": license}}

// Prepare extracts the worker before publishing the application binary.
func Prepare(ctx context.Context, home string) error {
	path, err := binary.Resolve(ctx, home)
	if err != nil {
		return err
	}
	check, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(check, path, "--version")
	cmd.Env = []string{}
	if err = cmd.Run(); err != nil {
		return fault.New(diag.ExecutionFailed, diag.CodeWorkerStart, err)
	}
	return nil
}

func resolve(ctx context.Context) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return binary.Resolve(ctx, home)
}

func Prune(state *os.Root) { binary.Prune(state) }
