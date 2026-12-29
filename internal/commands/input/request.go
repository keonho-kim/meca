// Purpose: Bind request text to the selected paths captured when the user submits or queues it.
// Pattern: Immutable request value with worker-side reference preparation.
// Usage: Chat, steering and queued requests share Capture and Resolve.
// Related: internal/tui/session/tasks.go, internal/tui/composer/queue/state.go, internal/fileview/reader.go.
package input

import (
	"context"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/agent/work"
)

type Request struct {
	Text        string
	Paths       []string
	Images      []media.Image
	CompactOnly bool
}

const pathReferencesPrefix = "\nSelected path references (read only as needed):\n"

// TextBytes counts the resolved textual envelope without constructing it.
func (r Request) TextBytes() int {
	bytes := len(r.Text)
	if len(r.Paths) > 0 {
		bytes += len(pathReferencesPrefix) + len(r.Paths) - 1
		for _, path := range r.Paths {
			bytes += len(path)
		}
	}
	return bytes
}

func Capture(text string, paths []string, images ...media.Image) Request {
	return Request{Text: text, Paths: slices.Clone(paths), Images: slices.Clone(images)}
}

func (r Request) Body() string { return withPaths(r.Text, r.Paths) }

// Resolve runs on the request worker; unavailable references are omitted as in normal browsing.
func (r Request) Resolve(ctx context.Context, exists func(context.Context, string) bool) string {
	if len(r.Paths) == 0 || exists == nil {
		return r.Body()
	}
	paths := make([]string, 0, len(r.Paths))
	for _, path := range r.Paths {
		if ctx.Err() != nil {
			break
		}
		if exists(ctx, path) {
			paths = append(paths, path)
		}
	}
	return withPaths(r.Text, paths)
}

func withPaths(text string, paths []string) string {
	if len(paths) > 0 {
		text += pathReferencesPrefix + strings.Join(paths, "\n")
	}
	return text
}

// ExecutionMode resolves the mode for this action without changing the saved session.
func (r Request) ExecutionMode(saved work.Mode) work.Mode {
	if r.CompactOnly {
		return work.Single
	}
	return saved
}
