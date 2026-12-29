// Purpose: Recover missing Return and Option modifiers for the local Mac composer.
// Pattern: Lazy read-only CoreGraphics binding.
// Usage: Session startup enables this on the local desktop only.
// Related: internal/tui/session/keys.go, internal/tui/session/composer_keys.go.
package session

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/gdamore/tcell/v3"
)

// Read current modifiers only when an ambiguous key arrives. No event tap,
// keyboard listener or terminal profile changes are involved.
var macFlags = sync.OnceValue(func() func(int32) uint64 {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LOCAL|purego.RTLD_LAZY)
	if err != nil {
		return nil
	}
	addr, err := purego.Dlsym(lib, "CGEventSourceFlagsState")
	if err != nil {
		_ = purego.Dlclose(lib)
		return nil
	}
	var flags func(int32) uint64
	purego.RegisterFunc(&flags, addr)
	return flags
})

func desktopModifiers() tcell.ModMask {
	flags := macFlags()
	if flags == nil {
		return 0
	}
	const shift, option = 1 << 17, 1 << 19
	mask := flags(0) // kCGEventSourceStateCombinedSessionState
	var result tcell.ModMask
	if mask&shift != 0 {
		result |= tcell.ModShift
	}
	if mask&option != 0 {
		result |= tcell.ModAlt
	}
	return result
}
