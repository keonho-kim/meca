// Purpose: Read a bounded viewport image with one allocation and an explicit delivery reservation.
// Pattern: Session-owned file capture with caller-owned image lifetime.
// Usage: Session.Run returns a Page whose caller must Close after image decoding.
// Related: internal/tools/browser/results.go, internal/tools/local/browser.go.
package browser

import (
	"context"
	"os"
	"path/filepath"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (s *Session) screenshot(ctx context.Context, observeURL bool) (out Page, err error) {
	memory := processmemory.NewPayloadLease()
	defer func() {
		if err != nil {
			memory.Close()
		}
	}()
	if err = memory.Resize(surface.FrameLimit); err != nil {
		return Page{}, err
	}
	path := filepath.Join(s.work, "viewport.png")
	defer os.Remove(path)
	var receipt captured
	if observeURL {
		receipt, err = s.inspectWithURL(ctx, 32<<10, []string{"screenshot", path})
	} else {
		receipt, err = s.invoke(ctx, "screenshot", path)
	}
	receipt.Close()
	if err != nil {
		return Page{}, err
	}
	data, err := surface.ReadPNG(path)
	if err != nil {
		return Page{}, err
	}
	if err = ctx.Err(); err != nil {
		return Page{}, err
	}
	if err = memory.Resize(len(data)); err != nil {
		return Page{}, err
	}
	return Page{URL: s.redact(s.Current()), Text: diag.Text(diag.BrowserScreenshot), Untrusted: true, Image: data, memory: memory}, nil
}
