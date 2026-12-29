//go:build linux || darwin || windows

// Purpose: Verify a native query returns the current process resident memory.
// Pattern: Native OS boundary test.
// Usage: go test ./internal/processmemory; supported hosts run the native implementation.
// Related: internal/processmemory/resident_linux.go, internal/processmemory/resident_darwin.go.
package processmemory

import "testing"

func TestResidentBytes(t *testing.T) {
	value, err := ResidentBytes()
	if err != nil || value == 0 {
		t.Fatalf("current-process RSS=%d error=%v", value, err)
	}
}
