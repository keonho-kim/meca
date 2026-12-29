// Purpose: Bound native GUI helper output for both calls and previews.
// Pattern: io.Writer adapter without an unbounded ReaderFrom fast path.
// Usage: Set Limit before attaching a buffer to a process pipe.
// Related: internal/tools/browser/capture.go, internal/tools/desktop/cli.go.
package surface

import (
	"bytes"
	"io"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Output struct {
	buffer  bytes.Buffer
	Limit   int
	Limited bool
}

func (b *Output) Bytes() []byte { return b.buffer.Bytes() }

func (b *Output) Write(p []byte) (int, error) {
	if len(p) > b.Limit {
		b.Limited = true
		return 0, fault.Errorf(diag.SurfaceOutput)
	}
	n, err := b.buffer.Write(p)
	b.Limit -= n
	return n, err
}

// ReadFrom lets os/exec stream directly into the retained buffer. Limit the
// reader too, including the one byte needed to distinguish overflow from EOF.
func (b *Output) ReadFrom(src io.Reader) (int64, error) {
	n, err := b.buffer.ReadFrom(io.LimitReader(src, int64(b.Limit)+1))
	if n > int64(b.Limit) {
		b.buffer.Truncate(b.buffer.Len() - 1)
		b.Limited = true
		b.Limit = 0
		return n - 1, fault.Errorf(diag.SurfaceOutput)
	}
	b.Limit -= int(n)
	return n, err
}
