// Purpose: Verify Linux available and resident memory parsing.
// Pattern: Pure procfs fixture tests.
// Usage: go test ./internal/processmemory on Linux.
// Related: internal/processmemory/pressure_linux.go, internal/processmemory/resident_linux.go.
package processmemory

import (
	"strings"
	"testing"
)

func TestAvailableMemory(t *testing.T) {
	value, err := availableMemory(strings.NewReader("MemTotal: 9000 kB\nMemAvailable: 2048 kB\n"))
	if err != nil || value != 2<<20 {
		t.Fatal(value, err)
	}
	for _, text := range []string{"", "MemAvailable: bad kB", "MemAvailable: 18446744073709551615 kB", "MemFree: 100 kB"} {
		if _, err := availableMemory(strings.NewReader(text)); err == nil {
			t.Fatal("invalid memory snapshot accepted", text)
		}
	}
}

func TestResidentPages(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		pageSize   uint64
		want       uint64
		invalid    bool
	}{
		{"4KiB pages", "1000 42 7 2 0 3 0\n", 4096, 42 * 4096, false},
		{"16KiB pages", "1000\t42 7 2 0 3 0\n", 16384, 42 * 16384, false},
		{"missing", "1000", 4096, 0, true},
		{"not a count", "1000 invalid", 4096, 0, true},
		{"negative", "1000 -1", 4096, 0, true},
		{"overflow", "1000 18446744073709551615", 4096, 0, true},
		{"invalid page size", "1000 42", 0, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := residentPages([]byte(tc.text), tc.pageSize)
			if (err != nil) != tc.invalid || got != tc.want {
				t.Fatalf("bytes=%d error=%v; want bytes=%d invalid=%t", got, err, tc.want, tc.invalid)
			}
		})
	}
}
