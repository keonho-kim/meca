// Purpose: Replace one complete UTF-8 file after rechecking its original identity and revision.
// Pattern: Same-directory durable replacement.
// Usage: Reader.Save is called while the server owns a workspace effect lease.
// Related: internal/fileview/editor.go.
package fileview

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/atomicfile"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
)

func (e *Reader) Save(ctx context.Context, scope policy.Scope, path, text, revision string) (Document, error) {
	var doc Document
	if len(text) > EditorBytes || !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 || len(revision) != 64 {
		return doc, fault.New(diag.InvalidArgument, diag.UIEditorInvalid)
	}
	t, body, info, err := e.editSource(ctx, scope, path)
	if err != nil {
		return doc, err
	}
	if e.redact(t.Absolute) != t.Absolute || body == nil || !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return doc, fault.New(diag.PermissionDenied, diag.UIEditorReadOnly)
	}
	original := string(body)
	if e.redact(original) != original {
		return doc, fault.New(diag.PermissionDenied, diag.UIEditorReadOnly)
	}
	if documentRevision(body) != revision {
		return doc, fault.New(diag.Conflict, diag.UIEditorChanged)
	}
	if e.redact(text) != text {
		return doc, fault.New(diag.PermissionDenied, diag.UIEditorReadOnly)
	}
	if text == original {
		tag, err := MetadataRevision(t.Root, t.Relative, info)
		return Document{Path: e.redact(t.Absolute), Revision: revision, WatchRevision: tag, Editable: true}, err
	}
	parent := filepath.Dir(t.Relative)
	var written os.FileInfo
	err = atomicfile.Publish(t.Root, filepath.Join(parent, ".meca-edit-"), 0600, func(f *os.File) error {
		if _, err := f.WriteString(text); err != nil {
			return err
		}
		if err := f.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
		var statErr error
		written, statErr = f.Stat()
		return statErr
	}, func(tmp string) error {
		current, currentBody, currentInfo, err := e.editSource(ctx, scope, path)
		if err != nil {
			return err
		}
		if current.Absolute != t.Absolute || !os.SameFile(info, currentInfo) || currentBody == nil || documentRevision(currentBody) != revision {
			return fault.New(diag.Conflict, diag.UIEditorChanged)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := t.Root.Rename(tmp, t.Relative); err != nil {
			return err
		}
		return atomicfile.SyncDirectory(t.Root, parent)
	})
	if err != nil {
		return doc, err
	}
	watchRevision := ""
	// Rename changes ctime. Acknowledge the published entry, rather than the
	// temporary inode's pre-rename metadata. Concurrent external replacement
	// leaves no metadata shortcut; the next probe verifies the actual contents.
	if published, err := t.Root.Stat(t.Relative); err == nil && os.SameFile(written, published) && written.Size() == published.Size() && written.ModTime().Equal(published.ModTime()) {
		watchRevision, _ = MetadataRevision(t.Root, t.Relative, published)
	}
	return Document{Path: e.redact(t.Absolute), Text: text, Revision: documentRevision([]byte(text)), WatchRevision: watchRevision, Editable: true}, nil
}
