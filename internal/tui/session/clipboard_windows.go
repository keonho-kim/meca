// Purpose: Handle Windows clipboard shortcuts forwarded through the terminal.
// Pattern: Build-selected platform adapter.
// Usage: Copy asynchronously and paste literal text as one editor transaction.
// Related: internal/tui/session/paste.go.
package session

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"unsafe"

	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/platform"
	"github.com/keonho-kim/meca/internal/tui/input"
	"golang.org/x/sys/windows"
)

func windowsCopy(ctx context.Context, text string) error {
	ps, err := platform.WindowsPowerShell()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, ps, "-NoLogo", "-NonInteractive", "-NoProfile", "-STA", "-Command", "$ErrorActionPreference='Stop'; [Console]::InputEncoding=[Text.UTF8Encoding]::new($false); Add-Type -AssemblyName System.Windows.Forms; [Windows.Forms.Clipboard]::SetText([Console]::In.ReadToEnd())")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func windowsPasteKey(e *tcell.EventKey) bool {
	mod := e.Modifiers() & (tcell.ModCtrl | tcell.ModAlt | tcell.ModShift | tcell.ModMeta)
	return e.Key() == tcell.KeyInsert && mod == tcell.ModShift ||
		e.Key() == tcell.KeyCtrlV && (mod == 0 || mod == tcell.ModCtrl || mod == tcell.ModCtrl|tcell.ModShift) ||
		e.Key() == tcell.KeyRune && mod == tcell.ModCtrl|tcell.ModShift && (e.Physical() == tcell.KeyV || strings.EqualFold(e.Str(), "v"))
}

func (a *app) windowsPaste(e *tcell.EventKey) bool {
	if !windowsPasteKey(e) || !localWindows() {
		return false
	}
	a.pasteWindowsText(windowsText)
	return true
}

func (a *app) pasteWindowsText(snapshot func() (string, bool, bool)) {
	a.pasteBoundary(true)
	defer a.pasteBoundary(false)
	if a.pasted.editor == nil {
		return
	}
	text, tooLarge, available := snapshot()
	a.pasted.sawKey = available
	if a.pasted.singleLine {
		text = strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == '\t' {
				return -1
			}
			return r
		}, text)
	} else {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	}
	if tooLarge || len(text) > a.pasted.limit {
		a.pasted.overflow = true
	} else {
		a.pasted.text.WriteString(text)
	}
	// No text means the ordinary empty-paste path can try the image reader.
}

// Pin OpenClipboard/CloseClipboard to the same thread. Copy clipboard-owned
// memory before closing it, without treating a clipboard pointer as Go memory.
func windowsText() (string, bool, bool) {
	user := windows.NewLazySystemDLL("user32.dll")
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := user.NewProc("OpenClipboard").Call(0); ok == 0 {
		return "", false, true
	}
	defer user.NewProc("CloseClipboard").Call()
	h, _, _ := user.NewProc("GetClipboardData").Call(13) // CF_UNICODETEXT
	if h == 0 {
		return "", false, false
	}
	size, _, _ := kernel.NewProc("GlobalSize").Call(h)
	if size > 2*(input.MaxBytes+1) {
		return "", true, true
	}
	if size < 2 || size%2 != 0 {
		return "", false, true
	}
	ptr, _, _ := kernel.NewProc("GlobalLock").Call(h)
	if ptr == 0 {
		return "", false, true
	}
	defer kernel.NewProc("GlobalUnlock").Call(h)
	units := make([]uint16, size/2)
	if windows.ReadProcessMemory(windows.CurrentProcess(), ptr, (*byte)(unsafe.Pointer(&units[0])), size, nil) != nil {
		return "", false, true
	}
	return windows.UTF16ToString(units), false, true
}
