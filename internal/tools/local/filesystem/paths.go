// Purpose: Canonicalize file paths and reject direct file-tool access to protected state.
// Pattern: Filesystem boundary parser.
// Usage: Local file adapters resolve targets before scope and version checks.
// Related: internal/tools/local/filesystem/boundary.go.
package filesystem

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
)

func Within(parent, path string) bool {
	relative, err := filepath.Rel(parent, path)
	return err == nil && (relative == "." || filepath.IsLocal(relative))
}
func Canonical(path string) (string, error) {
	if !platform.ValidWorkspacePath(path) || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", faults.Errorf(diagcatalog.FilesystemExpectedAbsoluteFilesystemPath)
	}
	path = filepath.Clean(path)
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			resolved, err = physicalPath(resolved)
			if err != nil {
				return "", err
			}
			// Windows can report a missing path for a child of an ordinary file.
			// A new suffix is valid only beneath an existing directory.
			if len(tail) > 0 && runtime.GOOS == "windows" {
				info, err := os.Stat(resolved)
				if err != nil {
					return "", err
				}
				if !info.IsDir() {
					return "", &os.PathError{Op: "stat", Path: resolved, Err: syscall.ENOTDIR}
				}
			}
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", err
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		tail = append(tail, filepath.Base(path))
		path = parent
	}
}
func (b *Boundary) ReadTarget(path string) (string, error) {
	if !platform.ValidTarget(b.project, path) {
		return "", faults.Errorf(diagcatalog.PolicyInvalidPath)
	}
	absolute, err := Canonical(path)
	if err != nil {
		return "", err
	}
	if !platform.ValidTarget(b.project, absolute) {
		return "", faults.Errorf(diagcatalog.PolicyInvalidPath)
	}
	for _, secret := range b.protected {
		if Within(secret, absolute) {
			return "", faults.Errorf(diagcatalog.FilesystemProtectedPath, absolute)
		}
	}
	return absolute, nil
}

// OverlapsProtected checks a canonical tree, including protected descendants.
func (b *Boundary) OverlapsProtected(path string) bool {
	for _, secret := range b.protected {
		if Within(path, secret) || Within(secret, path) {
			return true
		}
	}
	return false
}

// CheckEntryMutation also protects state nested inside an entry that would be moved or removed.
func (b *Boundary) CheckEntryMutation(path string) error {
	if b.OverlapsProtected(path) {
		return faults.Errorf(diagcatalog.FilesystemProtectedPath, path)
	}
	return nil
}
