// Purpose: Cache the current rounded RSS label for the active terminal language.
// Pattern: Event-loop-owned projection with a native-reader boundary.
// Usage: The status clock and language adoption update one label reused by every screen.
// Related: internal/processmemory/resident_darwin.go, internal/processmemory/resident_linux.go, internal/tui/view/memory.go.
package session

import (
	"time"

	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tui/view"
)

type memoryUsage struct {
	read     func() (uint64, error)
	value    view.MemorySize
	label    string
	language locale.Language
}

func memoryInterval(active bool) time.Duration {
	if active {
		return 250 * time.Millisecond
	}
	return time.Second
}

func (m *memoryUsage) sample(language locale.Language) bool {
	read := m.read
	if read == nil {
		read = processmemory.ResidentBytes
	}
	value, err := read()
	if err != nil {
		value = 0
	}
	size := view.ResidentMemory(value)
	if size == m.value && m.language == language && m.label != "" {
		return false
	}
	m.value, m.language, m.label = size, language, size.Label(language)
	return true
}
