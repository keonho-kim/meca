//go:build darwin && !ios

// Purpose: Commit UTF-8 text once without installing a pasteboard change watcher.
// Pattern: Single-operation native pasteboard adapter.
// Usage: The short-lived MECA clipboard worker passes only the selected text.
// Related: third_party/clipboard/clipboard_pasteboard_darwin.go, third_party/clipboard/LICENSE.
package clipboard

import "context"

func PublishText(ctx context.Context, body []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	loadImageNative()
	if !clipboard_write_all([]darwinItem{{typ: _NSPasteboardTypeString, uti: utiPlainText, buf: body}}) {
		return ErrUnavailable
	}
	return nil
}
