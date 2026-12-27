// Purpose: Own deterministic Unicode input editing and shared immutable text/display snapshots.
// Pattern: Simple Module (deterministic input state).
// Usage: The terminal event loop owns and mutates one editor per input field.
// Related: internal/tui/input/navigation.go, internal/tui/input/layout.go, internal/tui/session/keys.go.
package input

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxBytes = 16 * 1024 * 1024

type Editor struct {
	runes        []rune
	Cursor       int
	bytes        int
	text         string
	display      string // Immutable prefixed snapshot sharing the body backing string.
	tail         *strings.Builder
	textCapacity int // Backing snapshot size, including prefixes, before suffix deletions.
	dirty        bool
	revision     uint64
	layout       editorLayout
	column       int
	vertical     bool
	boundaries   []boundaryPoint
	prefix       string
}

func (e *Editor) String() string {
	if e.dirty {
		e.text, e.dirty = string(e.runes), false
		e.textCapacity = len(e.text)
	}
	return e.text
}
func (e *Editor) Revision() uint64 { return e.revision }
func (e *Editor) Len() int         { return len(e.runes) }

// Restore adopts a saved draft as a new revision, so observers cannot confuse
// edits made after restoration with revisions from the temporary editor.
func (e *Editor) Restore(draft Editor) {
	revision := e.revision + 1
	*e = draft
	e.revision = revision
}

func (e *Editor) Before() string {
	if e.Cursor == len(e.runes) {
		return e.String()
	}
	return string(e.runes[:e.Cursor])
}
func (e *Editor) Set(s string) {
	e.runes = []rune(s)
	if !utf8.ValidString(s) {
		s = string(e.runes)
	}
	e.Cursor = len(e.runes)
	e.text, e.bytes, e.dirty = s, len(s), false
	e.textCapacity = len(s)
	e.display, e.tail = "", nil
	e.revision++
	e.vertical = false
	e.layout = editorLayout{}
	e.boundaries = nil
}

// Trigger scans only the word touching the cursor. Return a small independent
// string so an asynchronous lookup never pins a large draft.
func (e *Editor) Trigger() string {
	start, size := e.Cursor, 0
	for start > 0 && !unicode.IsSpace(e.runes[start-1]) {
		start--
		size += utf8.RuneLen(e.runes[start])
		if size > 1025 {
			return ""
		}
	}
	if start == e.Cursor {
		return ""
	}
	switch e.runes[start] {
	case '!':
		if e.Cursor != len(e.runes) {
			return ""
		}
		for _, r := range e.runes[:start] {
			if !unicode.IsSpace(r) {
				return ""
			}
		}
	case '$':
		if size > 513 {
			return ""
		}
		for _, r := range e.runes[start+1 : e.Cursor] {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == ':') {
				return ""
			}
		}
	case '@':
	default:
		return ""
	}
	return string(e.runes[start:e.Cursor])
}

// Complete replaces only the active trigger, leaving text after the cursor intact.
func (e *Editor) Complete(token, value string) {
	if token == "" || e.Trigger() != token || e.bytes-len(token)+len(value) > MaxBytes {
		return
	}
	e.replace(e.Cursor-utf8.RuneCountInString(token), e.Cursor, value)
}

func (e *Editor) Insert(s string) {
	if !utf8.ValidString(s) || e.bytes+len(s) > MaxBytes {
		return
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	e.replace(e.Cursor, e.Cursor, s)
}
func (e *Editor) replace(start, end int, s string) {
	if start == end && s == "" {
		return
	}
	e.invalidateBoundaries(start)
	e.invalidateLayout(start)
	r := []rune(s)
	removed := 0
	for _, value := range e.runes[start:end] {
		removed += utf8.RuneLen(value)
	}
	if !e.dirty && end == len(e.runes) {
		prefix := e.prompt()
		if s == "" {
			e.tail = nil
			e.text = e.text[:e.bytes-removed]
			if e.display != "" {
				e.display = e.display[:len(prefix)+len(e.text)]
			}
		} else {
			// Only extend an unchanged tail. Published windows and saved drafts
			// can still refer to the old bytes and must never see an overwrite.
			if e.tail == nil || removed != 0 || e.tail.Len() != len(e.display) {
				e.tail = new(strings.Builder)
				e.tail.Grow(len(prefix) + e.bytes - removed + len(s))
				e.tail.WriteString(prefix)
				e.tail.WriteString(e.text[:e.bytes-removed])
			}
			e.tail.WriteString(s)
			e.display = e.tail.String()
			e.text = e.display[len(prefix):]
			e.textCapacity = e.tail.Cap()
		}
		if len(e.text) == 0 || e.textCapacity > 4*max(1024, len(e.text)) {
			e.text = strings.Clone(e.text)
			e.display, e.tail = "", nil
			e.textCapacity = len(e.text)
		}
	} else {
		e.text, e.dirty = "", true
		e.display, e.tail = "", nil
	}
	e.bytes += len(s) - removed
	old := len(e.runes)
	next := old - (end - start) + len(r)
	if next > old {
		e.runes = append(e.runes, make([]rune, next-old)...)
	}
	copy(e.runes[start+len(r):], e.runes[end:old])
	copy(e.runes[start:], r)
	clear(e.runes[next:])
	e.runes = e.runes[:next]
	if next == 0 {
		e.runes = nil
	} else if cap(e.runes) > 4*max(1024, next) {
		e.runes = slices.Clone(e.runes)
	}
	e.Cursor = start + len(r)
	e.vertical = false
	e.revision++
}
func (e *Editor) Home() {
	e.vertical = false
	for e.Cursor > 0 && e.runes[e.Cursor-1] != '\n' {
		e.Cursor--
	}
}
func (e *Editor) End() {
	e.vertical = false
	for e.Cursor < len(e.runes) && e.runes[e.Cursor] != '\n' {
		e.Cursor++
	}
}
func (e *Editor) DeleteWord() {
	end := e.Cursor
	for e.Cursor > 0 && unicode.IsSpace(e.runes[e.Cursor-1]) {
		e.Cursor--
	}
	for e.Cursor > 0 && !unicode.IsSpace(e.runes[e.Cursor-1]) {
		e.Cursor--
	}
	e.replace(e.Cursor, end, "")
}
