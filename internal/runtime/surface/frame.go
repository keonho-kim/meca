// Purpose: Reserve the exact byte length and check image geometry once per native frame.
// Pattern: Bounded payload reader shared by files and Windows worker pipes.
// Usage: The caller owns the lease on success and releases it after delivery.
// Related: internal/tools/browser/screenshot.go, internal/tools/desktop/view.go.
package surface

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/processmemory"
)

const FrameLimit = 16 << 20

func ReadPNG(path string, lease *processmemory.PayloadLease) ([]byte, image.Config, error) {
	file, info, err := filemeta.Inspect(filemeta.OpenLeaf(nil, path, os.O_RDONLY, 0))
	if err != nil {
		return nil, image.Config{}, err
	}
	defer file.Close()
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > FrameLimit {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	if err := lease.Resize(int(info.Size())); err != nil {
		return nil, image.Config{}, err
	}
	data, cfg, err := ReadFrame(file, int(info.Size()))
	if err != nil {
		return nil, image.Config{}, err
	}
	var extra [1]byte
	if n, err := file.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	return data, cfg, nil
}

// ReadFrame consumes exactly the published payload, never the next message.
func ReadFrame(src io.Reader, size int) ([]byte, image.Config, error) {
	if size <= 0 || size > FrameLimit {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(src, data); err != nil {
		return nil, image.Config{}, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 3840*2160 {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	return data, cfg, nil
}
