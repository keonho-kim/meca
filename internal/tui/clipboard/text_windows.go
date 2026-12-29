// Purpose: Transfer Unicode text and typed bytes through Win32 clipboard handles.
// Pattern: Build-selected platform adapter.
// Usage: Workers own each clipboard transaction on a single thread.
// Related: internal/tui/clipboard/native_windows.go.
package clipboard

import (
	"context"
	"io"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	openClipboard  = user32.NewProc("OpenClipboard")
	closeClipboard = user32.NewProc("CloseClipboard")
	clipboardData  = user32.NewProc("GetClipboardData")
	available      = user32.NewProc("IsClipboardFormatAvailable")
	sizeOfGlobal   = kernel32.NewProc("GlobalSize")
	lockGlobal     = kernel32.NewProc("GlobalLock")
	unlockGlobal   = kernel32.NewProc("GlobalUnlock")
	moveMemory     = windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlMoveMemory")
)

const unicodeText = 13

func withClipboard(ctx context.Context, write bool, fn func() error) error {
	if !LocalPaste() {
		return os.ErrPermission
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var owner uintptr
	if write {
		// EmptyClipboard requires a non-null owner for subsequent SetClipboardData.
		class, _ := windows.UTF16PtrFromString("STATIC")
		var err error
		owner, _, err = user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
		if owner == 0 {
			return err
		}
		defer user32.NewProc("DestroyWindow").Call(owner)
	}
	for delay := time.Millisecond; ; delay = min(32*time.Millisecond, 2*delay) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ok, _, err := openClipboard.Call(owner); ok != 0 {
			break
		} else if err != windows.ERROR_ACCESS_DENIED {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	defer closeClipboard.Call()
	return fn()
}

func readGlobal(format uintptr, limit int) ([]byte, error) {
	if ok, _, _ := available.Call(format); ok == 0 {
		return nil, io.EOF
	}
	h, _, err := clipboardData.Call(format)
	if h == 0 {
		return nil, err
	}
	n, _, err := sizeOfGlobal.Call(h)
	if n == 0 {
		return nil, err
	}
	if n > uintptr(limit) {
		return nil, io.ErrShortBuffer
	}
	p, _, err := lockGlobal.Call(h)
	if p == 0 {
		return nil, err
	}
	defer unlockGlobal.Call(h)
	buf := make([]byte, int(n))
	moveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, n)
	return buf, nil
}

// ReadText distinguishes missing text (try an image) from a failed desktop read.
func ReadText(ctx context.Context, limit int) (text string, err error) {
	err = withClipboard(ctx, false, func() error {
		data, e := readGlobal(unicodeText, 2*(limit+1))
		if e != nil {
			return e
		}
		if len(data) < 2 || len(data)%2 != 0 {
			return os.ErrInvalid
		}
		text = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&data[0])), len(data)/2))
		return nil
	})
	return
}

// Windows writes directly from its existing UI worker.
func copyFromInput(context.Context) int { return workerFailed }

// WriteText transfers ownership only after a complete, terminated string is ready.
func WriteText(ctx context.Context, text string) error {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	units, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	return publish(ctx, unicodeText, unsafe.Slice((*byte)(unsafe.Pointer(&units[0])), 2*len(units)))
}

func publish(ctx context.Context, format uintptr, data []byte) error {
	if len(data) == 0 || format == 0 {
		return os.ErrInvalid
	}
	n := uintptr(len(data))
	h, _, err := kernel32.NewProc("GlobalAlloc").Call(0x0042, n) // GMEM_MOVEABLE | GMEM_ZEROINIT
	if h == 0 {
		return err
	}
	defer func() {
		if h != 0 {
			kernel32.NewProc("GlobalFree").Call(h)
		}
	}()
	ptr, _, err := lockGlobal.Call(h)
	if ptr == 0 {
		return err
	}
	moveMemory.Call(ptr, uintptr(unsafe.Pointer(&data[0])), n)
	unlockGlobal.Call(h)
	return withClipboard(ctx, true, func() error {
		if ok, _, err := user32.NewProc("EmptyClipboard").Call(); ok == 0 {
			return err
		}
		if v, _, err := user32.NewProc("SetClipboardData").Call(format, h); v == 0 {
			return err
		}
		h = 0
		return nil
	})
}
