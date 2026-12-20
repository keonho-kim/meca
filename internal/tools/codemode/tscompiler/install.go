// Purpose: Resolve the private TypeScript compiler and its redistribution notices.
// Pattern: Target-specific embedded worker descriptor.
// Usage: Compile resolves the worker before launching a request.
// Related: internal/nativeruntime/install.go, devtools/cmd/tsbundle/main.go.
package tscompiler

import (
	"context"
	_ "embed"
	"os"

	"github.com/keonho-kim/meca/internal/nativeruntime"
)

//go:embed LICENSE
var license []byte

//go:embed NOTICE.txt
var notice []byte

var compiler = nativeruntime.Binary{Name: "typescript-7", File: "tsc", Digest: digest, Compressed: compressed, Notices: map[string][]byte{"LICENSE": license, "NOTICE.txt": notice}}

func resolve(ctx context.Context) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return compiler.Resolve(ctx, home)
}

func Prune(state *os.Root) { compiler.Prune(state) }
