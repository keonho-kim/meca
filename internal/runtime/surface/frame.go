// Purpose: Reserve the exact byte length and check image geometry once per native frame.
// Pattern: Bounded payload validation shared by native captures and guest replies.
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
	data := make([]byte, int(info.Size()))
	if _, err := io.ReadFull(file, data); err != nil {
		return nil, image.Config{}, err
	}
	var extra [1]byte
	if n, err := file.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	return CheckPNG(data)
}

// CheckPNG validates an already reserved frame without decoding its pixels.
func CheckPNG(data []byte) ([]byte, image.Config, error) {
	if len(data) > FrameLimit {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 3840*2160 {
		return nil, image.Config{}, fault.Errorf(diag.SurfaceFrame)
	}
	return data, cfg, nil
}
