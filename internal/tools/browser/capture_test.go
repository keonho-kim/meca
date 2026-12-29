// Purpose: Verify screenshot pixel and encoded byte limits.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/browser.
// Related: internal/tools/browser/capture.go, internal/tools/browser/screenshot.go.
package browser

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestCaptureByteLimit(t *testing.T) {
	const limit = 8192
	t.Run("accepted", func(t *testing.T) {
		body := strings.Repeat("x", limit)
		capture := &surface.Output{Limit: limit}
		if n, err := io.Copy(capture, struct{ io.Reader }{strings.NewReader(body)}); err != nil || n != limit || string(capture.Bytes()) != body || capture.Limited {
			t.Fatal("bounded content changed", n, err)
		}
	})
	for _, kind := range []string{"reader", "file"} {
		t.Run(kind, func(t *testing.T) {
			body := strings.Repeat("x", limit*8)
			var source io.Reader = struct{ io.Reader }{strings.NewReader(body)}
			if kind == "file" {
				file, err := os.CreateTemp(t.TempDir(), "output")
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				if _, err := file.WriteString(body); err != nil {
					t.Fatal(err)
				}
				if _, err := file.Seek(0, io.SeekStart); err != nil {
					t.Fatal(err)
				}
				source = file
			}
			capture := &surface.Output{Limit: limit}
			_, err := io.Copy(capture, source)
			if err == nil || !capture.Limited || len(capture.Bytes()) > limit {
				t.Fatalf("capture bypassed ceiling: error=%v, limited=%v, bytes=%d", err, capture.Limited, len(capture.Bytes()))
			}
		})
	}
}

func TestViewportPixels(t *testing.T) {
	var source bytes.Buffer
	if err := png.Encode(&source, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	original := source.Bytes()
	for _, huge := range []bool{false, true} {
		data := bytes.Clone(original)
		if huge {
			binary.BigEndian.PutUint32(data[16:20], 4096)
			binary.BigEndian.PutUint32(data[20:24], 4096)
			binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
		}
		path := filepath.Join(t.TempDir(), "viewport.png")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		lease := processmemory.NewPayloadLease()
		got, _, err := surface.ReadPNG(path, lease)
		lease.Close()
		if huge {
			if err == nil || got != nil {
				t.Fatal("oversized pixels admitted")
			}
		} else if err != nil || !bytes.Equal(got, data) {
			t.Fatal("valid PNG changed", err)
		}
	}
}
