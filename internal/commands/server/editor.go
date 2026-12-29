// Purpose: Expose optional workspace edit, version, directory and watch capabilities.
// Pattern: Consumer-owned capability interfaces over scoped file operations.
// Usage: Editors reserve paths for changes. Observers revalidate access before publication.
// Related: internal/commands/server/workspace.go, internal/commands/server/file_effect.go.
package server

import (
	"context"

	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/policy"
)

type editor interface {
	Edit(context.Context, policy.Scope, string) (fileview.Document, error)
	Save(context.Context, policy.Scope, string, string, string) (fileview.Document, error)
}

func (s *Service) Editor(ctx context.Context, path, text, revision string, save bool) (fileview.Document, error) {
	op, err := beginFiles[editor](s, ctx)
	if err != nil {
		return fileview.Document{}, err
	}
	defer op.done()
	if !save {
		return op.files.Edit(op.ctx, op.scope, path)
	}
	ctx, release, err := s.beginFileEffect(op.ctx, op.scope, path)
	if err != nil {
		return fileview.Document{}, err
	}
	defer release()
	return op.files.Save(ctx, op.scope, path, text, revision)
}

type editorProbe interface {
	Probe(context.Context, policy.Scope, string, string) (fileview.DocumentVersion, error)
}

func (s *Service) EditorProbe(ctx context.Context, path, known string) (fileview.DocumentVersion, error) {
	op, err := beginFiles[editorProbe](s, ctx)
	if err != nil {
		return fileview.DocumentVersion{}, err
	}
	defer op.done()
	return op.files.Probe(op.ctx, op.scope, path, known)
}

type fileWatcher interface {
	Watch(context.Context, policy.Scope, string, func(fileview.FileChange) error) error
}

func (s *Service) WatchFiles(ctx context.Context, path string, notify func(fileview.FileChange) error) error {
	op, err := beginFiles[fileWatcher](s, ctx)
	if err != nil {
		return err
	}
	defer op.done()
	return op.files.Watch(op.ctx, op.scope, path, func(change fileview.FileChange) error {
		files, current, err := s.fileSettings()
		if err != nil {
			return err
		}
		if change.Refresh {
			if _, err := files.Reference(op.ctx, current, path); err != nil {
				return err
			}
		}
		return notify(change)
	})
}

type folderCreator interface {
	CreateDirectory(context.Context, policy.Scope, string, string) (string, error)
}

func (s *Service) CreateFolder(ctx context.Context, parent, name string) (string, error) {
	op, err := beginFiles[folderCreator](s, ctx)
	if err != nil {
		return "", err
	}
	defer op.done()
	ctx, release, err := s.beginFileEffect(op.ctx, op.scope, parent)
	if err != nil {
		return "", err
	}
	defer release()
	return op.files.CreateDirectory(ctx, op.scope, parent, name)
}
