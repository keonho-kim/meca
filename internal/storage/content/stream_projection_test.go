// Purpose: Verify bounded streaming projections and masked JSON output.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/storage/content.
// Related: internal/storage/content/stream_projection.go, internal/redaction/chunks.go, internal/storage/content/prefix_stream.go.
package content

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/keonho-kim/meca/internal/redaction"
)

func TestStreamMaskedPreservesJSONAcrossEveryInputBoundary(t *testing.T) {
	var registry redaction.Registry
	if err := registry.Remember("secret-canary"); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"data":"` + strings.Repeat("x", 8<<10-4) + `\ud83d\ude00 \u0073ecret-canary ` + strings.Repeat("y", 20<<10) + `","number":9007199254740993123456789}`)
	for _, size := range []int{1, 7, 8192, 32768} {
		var out bytes.Buffer
		pump := func(ctx context.Context, emit func([]byte) error) error {
			for at := 0; at < len(raw); at += size {
				if err := emit(raw[at:min(at+size, len(raw))]); err != nil {
					return err
				}
			}
			return nil
		}
		if err := StreamMasked(t.Context(), &out, true, pump, registry.NewChunkMask); err != nil {
			t.Fatal(size, err)
		}
		if !json.Valid(out.Bytes()) || strings.Contains(out.String(), "secret-canary") || !strings.Contains(out.String(), "[redacted]") || !strings.Contains(out.String(), "😀") || !strings.Contains(out.String(), "9007199254740993123456789") {
			t.Fatal("stream changed values or exposed a secret", size)
		}
	}
}

func TestWideFramePreview(t *testing.T) {
	raw := []byte(`"` + strings.Repeat("abcdef", 50000) + `"`)
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithWindowSize(1<<20))
	if err != nil {
		t.Fatal(err)
	}
	body := encoder.EncodeAll(raw, nil)
	encoder.Close()
	var codec Codec
	defer codec.Close()
	if _, err := codec.Restore(2, len(raw), ID(raw), body); err != nil {
		t.Fatal("fixture was not a supported payload", err)
	}
	if _, _, err := StreamTextPrefix(t.Context(), 2, len(raw), ID(raw), bytes.NewReader(body), 128, false, nil); err != nil {
		t.Fatalf("valid payload cannot be previewed: %v", err)
	}
}

type evidencePage struct{ strings.Builder }

func (p *evidencePage) ResetText()  { p.Reset() }
func (p *evidencePage) ResumeText() {}
func (p *evidencePage) Ready() bool { return p.Len() > 0 }

func TestEvidenceResumeMasksAcrossPages(t *testing.T) {
	var registry redaction.Registry
	if err := registry.Remember("secret-canary"); err != nil {
		t.Fatal(err)
	}
	prefix := strings.Repeat("a", 8190)
	text := prefix + "secret-canary" + strings.Repeat("한", 100)
	raw := []byte(`{"content":"` + text + `"}`)
	original := bytes.NewReader(raw)
	r := EvidenceRange{ReadAt: func(_ context.Context, b []byte, off int64) (int, error) { return original.ReadAt(b, off) }}
	pump := func(_ context.Context, emit func([]byte) error) error {
		split := len(prefix) + 64
		if err := emit(raw[:split]); err != nil {
			return err
		}
		return emit(raw[split:])
	}
	var first, second evidencePage
	if err := r.Project(t.Context(), &first, pump, registry.NewChunkMask); err != nil || r.Offset == 0 {
		t.Fatal("no continuation", err)
	}
	if err := r.Project(t.Context(), &second, nil, registry.NewChunkMask); err != nil {
		t.Fatal(err)
	}
	if first.String()+second.String() != registry.Redact(text) {
		t.Fatal("inconsistent masking across saved pages")
	}
}
