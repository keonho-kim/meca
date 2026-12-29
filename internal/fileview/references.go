// Purpose: Resolve selected file and directory paths under tool access policy.
// Pattern: Filesystem Adapter.
// Usage: Called by file browsing and selected-path revalidation.
// Related: internal/fileview/reader.go, internal/tools/local/references_test.go.
package fileview

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/policy"
)

type Reference struct {
	Path      string
	Directory bool
}

func (e *Reader) Reference(ctx context.Context, scope policy.Scope, path string) (Reference, error) {
	if err := ctx.Err(); err != nil {
		return Reference{}, err
	}
	t, err := e.resolve(scope, path)
	if err != nil {
		return Reference{}, err
	}
	info, err := t.Root.Stat(t.Relative)
	if err != nil {
		return Reference{}, err
	}
	relative, err := filepath.Rel(e.project, t.Absolute)
	if err != nil || !filepath.IsLocal(relative) {
		relative = t.Absolute
	}
	relative = filepath.ToSlash(relative)
	if info.IsDir() && !strings.HasSuffix(relative, "/") {
		relative += "/"
	}
	return Reference{Path: relative, Directory: info.IsDir()}, nil
}
