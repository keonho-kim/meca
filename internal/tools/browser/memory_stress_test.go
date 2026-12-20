// Purpose: Verify browser observation identity, admission and count/byte retention boundaries.
// Pattern: Deterministic resource contracts over isolated disk artifacts.
// Usage: go test ./internal/tools/browser -run 'TestBrowser(Unchanged|Observation|MemoryAdmission)'.
// Related: internal/tools/browser/results.go, internal/processmemory/payload.go.
package browser

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/processmemory"
)

func TestBrowserUnchangedObservationRetainsIdentity(t *testing.T) {
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.work = t.TempDir()
	raw := json.RawMessage(`{"text":"` + strings.Repeat("x", 4096) + `"}`)
	first, err := s.store(raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		page, err := s.store(raw, 0)
		if err != nil || !page.Unchanged || page.id != first.id || page.Text != "" {
			t.Fatal(page, err)
		}
	}
	if len(s.results) != 1 {
		t.Fatal("unchanged observations allocated new receipts")
	}
}

func TestBrowserObservationRetentionBoundaries(t *testing.T) {
	for _, size := range []int{4096, 3 << 20} {
		t.Run(fmt.Sprintf("bytes-%d", size), func(t *testing.T) {
			s := New("", "", func(text string) string { return text }, nil, nil)
			s.work = t.TempDir()
			raw := json.RawMessage(`{"text":"` + strings.Repeat("x", size) + `"}`)
			first, err := s.store(raw, 1024)
			if err != nil || first.NextCursor == "" {
				t.Fatal(first, err)
			}
			// Reach the first eviction exactly: the next receipt crosses either budget.
			capacity := min(maxResults, maxRetainedBytes/(size-len(first.Text)))
			latest := first
			for index := 1; index <= capacity; index++ {
				s.setAddress(fmt.Sprintf("http://fixture/%d", index))
				latest, err = s.store(raw, 1024)
				if err != nil {
					t.Fatal(err)
				}
				if index < capacity {
					if _, err := os.Stat(filepath.Join(s.work, first.id)); err != nil {
						t.Fatal("observation evicted before either budget was reached", err)
					}
				}
			}
			if _, err := s.page(Request{Cursor: first.NextCursor}); err == nil {
				t.Fatal("evicted receipt remained readable")
			}
			if _, err := os.Stat(filepath.Join(s.work, first.id)); !os.IsNotExist(err) {
				t.Fatal("evicted observation retained disk artifacts", err)
			}
			var retained int64
			err = filepath.WalkDir(s.work, func(_ string, file fs.DirEntry, err error) error {
				if err != nil || file.IsDir() {
					return err
				}
				info, err := file.Info()
				if err == nil {
					retained += info.Size()
				}
				return err
			})
			if err != nil || len(s.results) > maxResults || retained > maxRetainedBytes {
				t.Fatal("retention budget exceeded", len(s.results), retained, err)
			}
			page, err := s.page(Request{Cursor: latest.NextCursor, Limit: 32})
			if err != nil || page.Text != strings.Repeat("x", 32) {
				t.Fatal("newest retained receipt became unreadable", page, err)
			}
		})
	}
}

func TestBrowserMemoryAdmission(t *testing.T) {
	blocker := processmemory.NewPayloadLease()
	defer blocker.Close()
	if err := blocker.Resize(int(processmemory.PayloadBytes)); err != nil {
		t.Fatal(err)
	}
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.work = t.TempDir()
	raw := json.RawMessage(`{"text":"bounded"}`)
	if _, err := s.store(raw, 0); err == nil {
		t.Fatal("observation ignored exhausted memory admission")
	}
	if _, err := s.invoke(t.Context(), "snapshot"); err == nil {
		t.Fatal("capture ignored exhausted memory admission")
	}
	if _, err := s.screenshot(t.Context()); err == nil {
		t.Fatal("screenshot ignored exhausted memory admission")
	}
	files, err := os.ReadDir(s.work)
	if err != nil || len(files) != 0 || len(s.results) != 0 {
		t.Fatal("refused observation retained artifacts", len(files), err)
	}
	blocker.Close()
	if _, err := s.store(raw, 0); err != nil {
		t.Fatal("observation failed after memory release", err)
	}
	probe := processmemory.NewPayloadLease()
	defer probe.Close()
	if err := probe.Resize(int(processmemory.PayloadBytes)); err != nil {
		t.Fatal("completed observation retained a reservation", err)
	}
}
