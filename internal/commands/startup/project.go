// Purpose: Resolve a readable real project directory independently of executable flags or distribution.
// Pattern: Filesystem startup boundary.
// Usage: CLI argument parsing and the terminal conversation picker share this path contract.
// Related: internal/commands/startup/parse.go, internal/tui/startup/resume.go.
package startup

import (
	"os"
	"path/filepath"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
)

func ResolveProject(path, cwd string) (string, string, error) {
	if !platform.ValidWorkspacePath(path) {
		return "", "", faults.Errorf(diagcatalog.PolicyInvalidPath)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	real, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", faults.Errorf(diagcatalog.StartupProjectDirectory, err)
	}
	if !platform.ValidWorkspacePath(real) {
		return "", "", faults.Errorf(diagcatalog.PolicyInvalidPath)
	}
	file, err := os.Open(real)
	if err != nil {
		return "", "", err
	}
	info, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil {
		return "", "", statErr
	}
	if closeErr != nil {
		return "", "", closeErr
	}
	if !info.IsDir() {
		return "", "", faults.Errorf(diagcatalog.StartupProjectPathMustBeADirectory)
	}
	return real, absolute, nil
}
