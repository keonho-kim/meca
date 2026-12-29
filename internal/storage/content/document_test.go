// Purpose: Verify anonymous compressed document storage, selected paging and quota fallback cleanup.
// Pattern: Content resource ownership tests.
// Usage: go test ./internal/storage/content -run TestDocument.
// Related: internal/storage/content/document.go, internal/storage/content/archive.go.
package content

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestDocumentOwnsPrivateSpillAndReturnsBudget(t *testing.T) {
	budget := NewBlockBudget(DocumentStorageBytes)
	doc, err := NewDocument(32, 128, budget)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	text := strings.Repeat("large document 한글\n", 10000)
	if _, err := doc.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := doc.Finish(); err != nil {
		t.Fatal(err)
	}
	file := doc.file
	if file == nil || !doc.Cached() {
		t.Fatal("large document did not spill")
	}
	if runtime.GOOS == "windows" {
		if reader, err := os.Open(file.Name()); err == nil {
			reader.Close()
			t.Fatal("private spill reopened")
		}
	} else {
		if _, err := os.Stat(file.Name()); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("spill retained a pathname", err)
		}
		if info, err := file.Stat(); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("spill permissions", info, err)
		}
	}
	page, err := doc.Page(65532, 128)
	if err != nil || string(page) != text[65532:65532+128] {
		t.Fatal("cross-block page", err)
	}
	if err := doc.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file.Name()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("spill survived close", err)
	}
	if budget.Used() != 0 {
		t.Fatal("compressed storage was retained")
	}
	if _, err := file.Stat(); err == nil {
		t.Fatal("file remained open", err)
	}
}

func TestDocumentQuotaFailurePreservesRequestedPage(t *testing.T) {
	doc, err := NewDocument(32, 128, NewBlockBudget(1))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	text := strings.Repeat("large document", 10000)
	if _, err := doc.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := doc.Finish(); err != nil {
		t.Fatal(err)
	}
	page, err := doc.Page(32, 128)
	if err != nil || string(page) != text[32:160] || doc.Cached() || doc.Failure() == nil {
		t.Fatal("cache failure lost a streaming page", err)
	}
}
