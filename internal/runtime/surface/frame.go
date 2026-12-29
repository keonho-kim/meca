// Purpose: Bound and verify ephemeral viewport images before exposing them to a viewer.
// Pattern: Shared PNG reader for the two GUI adapters.
// Usage: Callers reserve memory and own the temporary file and returned buffer.
// Related: internal/tools/browser/screenshot.go, internal/tools/desktop/view.go.
package surface

import (
	"image"
	_ "image/png"
	"io"
	"os"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

const FrameLimit = 16 << 20

func ReadPNG(path string) ([]byte, error) {
	file, info, err := filemeta.Inspect(os.Open(path))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > FrameLimit {
		return nil, fault.Errorf(diag.SurfaceFrame)
	}
	return ReadViewport(file, info.Size())
}

func ReadViewport(file *os.File, size int64) ([]byte, error) {
	config, format, err := image.DecodeConfig(file)
	if err != nil {
		return nil, err
	}
	if format != "png" || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 2560*1600 {
		return nil, fault.Errorf(diag.SurfaceFrame)
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data := make([]byte, int(size))
	if _, err = io.ReadFull(file, data); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, readErr := file.Read(extra[:]); n != 0 || readErr != io.EOF {
		return nil, fault.Errorf(diag.SurfaceFrame)
	}
	return data, nil
}
