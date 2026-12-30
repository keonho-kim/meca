// Purpose: Stop local decoders and archive copies between reads when their owner cancels.
// Pattern: Cooperative io.Reader adapter. The caller still owns and closes the source.
// Usage: Wrap bounded local inputs before handing them to image decoders or io.Copy.
// Related: internal/media/imagefile/decode.go, internal/tools/browser/runtime/extract.go.
package streamio

import (
	"context"
	"io"
)

type Reader struct {
	Context context.Context
	Source  io.Reader
}

func (r Reader) Read(p []byte) (int, error) {
	if err := r.Context.Err(); err != nil {
		return 0, err
	}
	return r.Source.Read(p)
}
