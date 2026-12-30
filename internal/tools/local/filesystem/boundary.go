// Purpose: Pin the project directory and guard private paths for dedicated file tools.
// Pattern: Filesystem access policy.
// Usage: Local Executor owns this guard; host shell execution uses the OS user permissions.
// Related: internal/tools/local/filesystem/paths.go, internal/tools/local/executor.go.
package filesystem

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/policy"
)

type Boundary struct {
	project, home, original string
	projectInfo             os.FileInfo
	protected               []string
}

func New(project, home, private string) (*Boundary, error) {
	original := filepath.Clean(project)
	project, err := Canonical(project)
	if err != nil {
		return nil, err
	}
	home, err = Canonical(home)
	if err != nil {
		return nil, err
	}
	privatePath := filepath.Clean(private)
	private, err = Canonical(private)
	if err != nil {
		return nil, err
	}
	info, _, err := filemeta.Pin(project)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, faults.Errorf(diagcatalog.FilesystemProjectRootMustBeADirectory)
	}
	b := &Boundary{project: project, original: original, home: home, projectInfo: info, protected: []string{private}}
	names := []string{statefs.DirectoryName, ".v", ".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", ".colima", ".orbstack", ".config/gcloud", ".config/gh", ".config/op", ".netrc", "Library/Keychains"}
	if runtime.GOOS == "windows" {
		names = append(names, "AppData/Local/MECA", "AppData/Local/Microsoft/Credentials", "AppData/Roaming/Microsoft/Credentials", "AppData/Roaming/GitHub CLI", "AppData/Roaming/Microsoft/Protect")
	}
	for _, name := range names {
		target := filepath.Join(home, name)
		if target == privatePath {
			continue
		}
		path, err := Canonical(target)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(b.protected, path) {
			b.protected = append(b.protected, path)
		}
	}
	return b, nil
}

func (b *Boundary) Project() string { return b.project }
func (b *Boundary) Home() string    { return b.home }

// ProjectPath accepts the configured root alias without resolving links inside a preview.
func (b *Boundary) ProjectPath(path string) (string, error) {
	root := b.project
	if b.original != root && filepath.IsAbs(path) && Within(b.original, path) {
		root = b.original
	}
	_, relative, err := policy.Resolve(root, b.home, policy.Directory, path)
	return relative, err
}

func (b *Boundary) Check() error {
	path, err := Canonical(b.project)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if path != b.project || !os.SameFile(info, b.projectInfo) {
		return faults.Errorf(diagcatalog.FilesystemProjectRootChanged, b.project)
	}
	return nil
}
