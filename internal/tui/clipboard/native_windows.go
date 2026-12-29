// Purpose: Read Windows image formats and local file drops without a shell.
// Pattern: Build-selected platform adapter.
// Usage: Desktop clipboard conversion is isolated from the terminal event loop.
// Related: internal/tui/clipboard/text_windows.go.
package clipboard

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/platform"
	"golang.org/x/sys/windows"
)

type imageSnapshot struct {
	Data    []byte
	FileURL string
}

var (
	errNoData      = io.EOF
	errImageLimit  = io.ErrShortBuffer
	errUnavailable = os.ErrPermission
	errUnsupported = os.ErrInvalid
)

func pngFormat() uintptr {
	name, _ := windows.UTF16PtrFromString("PNG")
	id, _, _ := user32.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
	return id
}

func nativeSelection(ctx context.Context) (value imageSnapshot, err error) {
	err = withClipboard(ctx, false, func() error {
		// File drops preserve original bytes. Only one fully-qualified local file is admitted.
		if ok, _, _ := available.Call(15); ok != 0 {
			drop, _, err := clipboardData.Call(15) // CF_HDROP
			if drop == 0 {
				return err
			}
			query := windows.NewLazySystemDLL("shell32.dll").NewProc("DragQueryFileW")
			count, _, _ := query.Call(drop, 0xffffffff, 0, 0)
			if count != 1 {
				return errUnsupported
			}
			n, _, _ := query.Call(drop, 0, 0, 0)
			if n == 0 || n > 4096 {
				return errUnsupported
			}
			path := make([]uint16, n+1)
			if read, _, _ := query.Call(drop, 0, uintptr(unsafe.Pointer(&path[0])), n+1); read != n {
				return errUnsupported
			}
			name := windows.UTF16ToString(path)
			if !windowsDrivePath(name) || !platform.ValidPath(name) {
				return errUnsupported
			}
			value.FileURL = platform.FileURL(name).String()
			return nil
		}
		if format := pngFormat(); format != 0 {
			data, err := readGlobal(format, media.MaxBytes)
			if err == nil {
				value.Data = data
				return nil
			}
			if !errors.Is(err, io.EOF) {
				return err
			}
		}
		// Windows can synthesize CF_BITMAP from a device-independent clipboard bitmap.
		if ok, _, _ := available.Call(2); ok == 0 {
			return errNoData
		}
		bitmap, _, err := clipboardData.Call(2)
		if bitmap == 0 {
			return err
		}
		value.Data, err = bitmapBytes(bitmap)
		return err
	})
	return
}

// Ask GDI for a standard 32-bit bitmap rather than parsing device-specific palettes.
func bitmapBytes(bitmap uintptr) ([]byte, error) {
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	var meta struct {
		Kind, Width, Height, Stride int32
		Planes, Depth               uint16
		Bits                        uintptr
	}
	if ok, _, err := gdi.NewProc("GetObjectW").Call(bitmap, unsafe.Sizeof(meta), uintptr(unsafe.Pointer(&meta))); ok == 0 {
		return nil, err
	}
	pixels := int64(meta.Width) * int64(meta.Height)
	if meta.Width <= 0 || meta.Height <= 0 || pixels > media.MaxPixels || pixels > (media.MaxBytes-54)/4 {
		return nil, errImageLimit
	}
	dc, _, err := gdi.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return nil, err
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	data := make([]byte, 54+pixels*4)
	copy(data, "BM")
	le := binary.LittleEndian
	le.PutUint32(data[2:], uint32(len(data)))
	le.PutUint32(data[10:], 54)
	le.PutUint32(data[14:], 40)
	le.PutUint32(data[18:], uint32(meta.Width))
	le.PutUint32(data[22:], uint32(meta.Height))
	le.PutUint16(data[26:], 1)
	le.PutUint16(data[28:], 32)
	n, _, _ := gdi.NewProc("GetDIBits").Call(dc, bitmap, 0, uintptr(meta.Height), uintptr(unsafe.Pointer(&data[54])), uintptr(unsafe.Pointer(&data[14])), 0)
	if n != uintptr(meta.Height) {
		return nil, io.ErrUnexpectedEOF
	}
	return data, nil
}
func nativeDrivePath(_ context.Context, path string) (string, error) {
	return filepath.FromSlash(path), nil
}
