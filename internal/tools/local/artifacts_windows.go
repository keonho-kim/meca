// Purpose: Place captured command output under the current Windows user profile.
// Pattern: Build-selected platform adapter.
// Usage: Executors hold an owner lock for each capture directory.
// Related: internal/tools/local/artifacts.go.
package local

import (
	"os"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

func artifactRoot() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	root, err := statefs.Open(filepath.Join(cache, "MECA", "output"))
	if err != nil {
		return "", err
	}
	return root.Name(), root.Close()
}
