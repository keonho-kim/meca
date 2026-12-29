// Purpose: Pin guarded project and volume roots independently of command or browser execution.
// Pattern: Owned filesystem resource with borrowed read and edit views.
// Usage: Workspaces open this for file browsing. Each tool executor owns its own access.
// Related: internal/tools/local/paths.go, internal/tools/local/executor.go, internal/fileview/reader.go.
package local

import (
	"context"
	"errors"
	"os"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
)

type FileAccess struct {
	Files         *fileview.Reader
	project, home string
	projectRoot   *os.Root
	volumeMu      sync.Mutex
	volumes       map[string]*os.Root
	redact        func(string) string
	boundary      *filesystem.Boundary
}

func OpenFiles(project, home, private string, redact func(string) string) (*FileAccess, error) {
	if redact == nil {
		return nil, fault.Errorf(diag.HeadlessASecretRedactorIsRequired)
	}
	boundary, err := filesystem.New(project, home, private)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(boundary.Project())
	if err != nil {
		return nil, err
	}
	f := &FileAccess{project: boundary.Project(), home: boundary.Home(), projectRoot: root, redact: redact, boundary: boundary}
	f.Files = fileview.NewGuarded(f.project, boundary.Check, func(scope policy.Scope, path string) (fileview.Target, error) {
		t, err := f.resolveTarget(scope, path)
		return fileview.Target{Absolute: t.absolute, Relative: t.relative, Root: t.root}, err
	}, func(text string) string { return f.redact(text) })
	return f, nil
}

func (f *FileAccess) SkillReader(redactRange func(string, int, int) (string, error), version func() int) *skills.Reader {
	return skills.New(f.project, f.home, skills.Options{Redact: f.redact, Check: f.boundary.SkillTarget, RedactRange: redactRange, Version: version})
}

func (f *FileAccess) MutateEntry(ctx context.Context, scope policy.Scope, change fileview.EntryMutation) (string, error) {
	return f.Files.MutateEntry(ctx, scope, change, f.boundary.CheckEntryMutation)
}

// Close follows the last reader and releases only the roots this access opened.
func (f *FileAccess) Close() error {
	err := f.projectRoot.Close()
	for _, root := range f.volumes {
		err = errors.Join(err, root.Close())
	}
	return err
}
