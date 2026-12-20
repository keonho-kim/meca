// Purpose: Resume a verified primary JSON string without replaying its preceding blocks.
// Pattern: A single forward decoder checkpoint, independent of the storage adapter.
// Usage: The caller supplies a verified block range reader for the exact same manifest.
// Related: internal/storage/content/evidence.go, internal/storage/sqlite/tool_history.go.
package content

import (
	"context"
	"io"
)

// EvidenceRange may pause only inside a selected text body. On the initial
// pass, the pump must still validate every byte before releasing any result.
type EvidenceRange struct {
	Offset int64
	Mask   func(string, bool) string
	ReadAt func(context.Context, []byte, int64) (int, error)
}

func (r *EvidenceRange) Project(ctx context.Context, out interface {
	TextWindow
	Ready() bool
	ResumeText()
}, pump func(context.Context, func([]byte) error) error, mask func() func(string, bool) string) error {
	stream := jsonOriginalStream{ctx: ctx, output: out, newMask: mask, evidence: &evidenceText{out: out}}
	at := r.Offset
	if at != 0 {
		stream.quoted, stream.mask = true, r.Mask
		stream.evidence.selected, stream.evidence.primary = true, true
		out.ResumeText()
	}
	r.Offset, r.Mask = 0, nil
	feed := func(b []byte) error {
		if r.Offset != 0 || (stream.evidence.selected && !stream.evidence.primary) {
			return nil
		}
		if err := stream.write(b); err != nil {
			return err
		}
		at += int64(len(b))
		if stream.quoted && stream.evidence.selected && stream.evidence.primary && out.Ready() && len(stream.pending) > 0 {
			// Re-read unconsumed escaped bytes. Only the mask holds a partial match.
			r.Offset = at - int64(len(stream.pending))
			r.Mask = stream.mask
		}
		return nil
	}
	if at == 0 {
		return pump(ctx, feed)
	}
	buf := make([]byte, BlockBytes/2)
	for r.Offset == 0 && stream.evidence.primary {
		n, err := r.ReadAt(ctx, buf, at)
		if n > 0 {
			if e := feed(buf[:n]); e != nil {
				return e
			}
		}
		if err != nil && err != io.EOF {
			return err
		}
		if n == 0 || err == io.EOF {
			if stream.evidence.primary && r.Offset == 0 {
				return io.ErrUnexpectedEOF
			}
			break
		}
	}
	return nil
}
