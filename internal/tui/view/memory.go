// Purpose: Quantize resident bytes into comparable display values before allocating header text.
// Pattern: Pure presentation value.
// Usage: Session compares MemorySize snapshots and formats only changed display values.
// Related: internal/tui/session/memory_usage.go, internal/tui/view/tokens.go.
package view

import "github.com/keonho-kim/meca/internal/locale"

// MemorySize is a comparable RSS display value, not an additional raw sample.
type MemorySize struct {
	amount uint64
	scale  uint8
}

// ResidentMemory rounds RSS to tenths of MiB or hundredths of GiB using integer arithmetic.
func ResidentMemory(bytes uint64) MemorySize {
	if bytes == 0 {
		return MemorySize{}
	}
	unit, scale := uint64(1<<20), uint64(10)
	if bytes >= 1<<30 {
		unit, scale = 1<<30, 100
	}
	return MemorySize{amount: bytes/unit*scale + (bytes%unit*scale+unit/2)/unit, scale: uint8(scale)}
}

// Label localizes an already quantized value without changing integer RSS rounding.
func (m MemorySize) Label(language locale.Language) string {
	if m.scale == 0 {
		return language.Text("MEM") + " —"
	}
	// Even maximum uint64 RSS produces a scaled amount below 2^41. Converting
	// after integer quantization preserves the one/two displayed decimal places.
	value := float64(m.amount) / float64(m.scale)
	if m.scale == 100 {
		return language.Format("%s %.2f GiB", language.Text("MEM"), value)
	}
	return language.Format("%s %.1f MiB", language.Text("MEM"), value)
}
