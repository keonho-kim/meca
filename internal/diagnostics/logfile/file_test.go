// Purpose: Verify process-owned private log rotation preserves live writers and bounded archives.
// Pattern: Filesystem lifecycle tests.
// Usage: go test ./internal/diagnostics/logfile.
// Related: internal/diagnostics/logfile/file.go, internal/diagnostics/logfile/retention.go.
package logfile

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/filemeta"
)

func TestLogFileRotationAndLiveOwnerPreservation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	first, err := OpenFile(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	for range 14 {
		if _, err := first.Write(bytes.Repeat([]byte("x"), 1<<20)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, first.name))
	if err != nil {
		t.Fatal(err)
	}
	bytes := int64(0)
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		bytes += info.Size()
		if !filemeta.Private(filepath.Join(dir, first.name, e.Name()), info) {
			t.Fatal("non-private log file")
		}
	}
	if len(entries) != 3 || bytes > 3*maxFileBytes {
		t.Fatalf("files=%d bytes=%d", len(entries), bytes)
	}
	for range 12 {
		f, err := OpenFile(t.Context(), dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte("record\n")); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := first.Write([]byte("still-live\n")); err != nil {
		t.Fatal("cleanup removed a live process log", err)
	}
	if err := first.Interrupt(); err != nil {
		t.Fatal(err)
	}
	if n, err := first.Write([]byte("late record")); n != 0 || !errors.Is(err, os.ErrClosed) {
		t.Fatalf("interrupted writer accepted more data: %d, %v", n, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal("interrupted writer failed to release its lease", err)
	}
	if count := runDirectories(t, dir); count > retainedRuns+2 {
		t.Fatalf("unbounded inactive directories: %d", count)
	}
}

func TestInterruptedRotationRetention(t *testing.T) {
	directory := t.TempDir()
	for i := 0; i < retainedRuns+3; i++ {
		file, err := OpenFile(t.Context(), directory)
		if err != nil {
			t.Fatal(err)
		}
		name := file.name
		if _, err := file.Write([]byte("old record\n")); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(directory, name, "current.jsonl"), filepath.Join(directory, name, "previous-1.jsonl")); err != nil {
			t.Fatal(err)
		}
	}
	current, err := OpenFile(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	if count := runDirectories(t, directory); count > retainedRuns+1 {
		t.Fatalf("interrupted rotation directories evade retention: %d directories, limit %d", count, retainedRuns+1)
	}
}

func runDirectories(t *testing.T, directory string) int {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "run-") {
			count++
		}
	}
	return count
}
