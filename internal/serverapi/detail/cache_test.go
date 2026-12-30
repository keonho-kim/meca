// Purpose: Verify one-load paging, masking revisions and private spool cleanup in the API detail adapter.
// Pattern: Deterministic cache and resource lifecycle tests.
// Usage: go test -race ./internal/serverapi/detail -run TestCache.
// Related: internal/serverapi/detail/cache.go, internal/serverapi/detail/document.go.
package detail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/content"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/testfs"
)

func cacheFixture(t testing.TB, value *record.Event) (*Cache, Request, *atomic.Int64, *credentials.Vault) {
	t.Helper()
	c := NewCache()
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	vault := &credentials.Vault{}
	loads := &atomic.Int64{}
	r := Request{Session: "selected-session", Source: server.DetailSource{Tool: record.EventReference{Sequence: 1}}, Version: vault.RedactionVersion, NewMask: vault.NewChunkMask, Load: func(func(int) error) (server.DetailOriginal, error) {
		loads.Add(1)
		return server.DetailOriginal{Tool: value}, nil
	}}
	return c, r, loads, vault
}

func TestCachePagesLoadOnceAndRefreshMask(t *testing.T) {
	value := &record.Event{Kind: "tool_succeeded", Text: strings.Repeat("x", 128<<10) + "future-key"}
	c, request, loads, vault := cacheFixture(t, value)
	var joined []byte
	for {
		page, total, _, err := c.Read(t.Context(), request, int64(len(joined)), 64<<10)
		if err != nil {
			t.Fatal(err)
		}
		joined = append(joined, page...)
		if int64(len(joined)) == total {
			break
		}
	}
	if !json.Valid(joined) || !bytes.Contains(joined, []byte("future-key")) || loads.Load() != 1 {
		t.Fatal("original was not paged once")
	}
	vault.Remember("future-key")
	page, _, _, err := c.Read(t.Context(), request, int64(len(joined)-128), 1024)
	if err != nil || bytes.Contains(page, []byte("future-key")) || !bytes.Contains(page, []byte("[redacted]")) || loads.Load() != 2 {
		t.Fatal(string(page), loads.Load(), err)
	}
}

func TestCacheConcurrentPagesLoadOnce(t *testing.T) {
	c, request, loads, _ := cacheFixture(t, &record.Event{Text: strings.Repeat("x", 128<<10)})
	var workers sync.WaitGroup
	for i := range 4 {
		workers.Go(func() {
			if _, _, _, err := c.Read(t.Context(), request, int64(i*1024), 1024); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	if loads.Load() != 1 {
		t.Fatal("concurrent paging reloaded the original", loads.Load())
	}
}

func TestCacheSpoolFollowsSelectedSession(t *testing.T) {
	value := &record.Event{Text: strings.Repeat("x", 128<<10)}
	c, request, _, _ := cacheFixture(t, value)
	if _, _, _, err := c.Read(t.Context(), request, 0, 1024); err != nil {
		t.Fatal(err)
	}
	first := c.slots[0].value.document
	value.Text, request.Source.Tool.Sequence = "small", 2
	if _, _, _, err := c.Read(t.Context(), request, 0, 1024); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Page(0, 32); err != nil {
		t.Fatal("another document evicted a live view", err)
	}
	if err := c.CloseSession("another-session"); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Page(0, 32); err != nil {
		t.Fatal("unrelated session closed this document", err)
	}
	if err := c.CloseSession(request.Session); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Page(0, 32); !errors.Is(err, os.ErrClosed) {
		t.Fatal("session retained a readable original", err)
	}
	if c.budget.Used() != 0 {
		t.Fatal("session retained compressed storage")
	}
}

func TestCacheWorksWithoutTemporaryStorage(t *testing.T) {
	testfs.UnavailableTemp(t)
	c, request, loads, _ := cacheFixture(t, &record.Event{Text: strings.Repeat("x", 128<<10)})
	for _, offset := range []int64{0, 1024} {
		page, total, _, err := c.Read(t.Context(), request, offset, 1024)
		if err != nil || len(page) != 1024 || total <= 128<<10 {
			t.Fatal(len(page), total, err)
		}
	}
	if loads.Load() != 2 {
		t.Fatal("uncached original did not reload")
	}
}

func TestCacheLargeCompressedDocumentAndIndependentViews(t *testing.T) {
	value := &record.Event{Kind: "tool_succeeded", Text: strings.Repeat("x", 65<<20)}
	c, request, loads, _ := cacheFixture(t, value)
	first, total, _, err := c.Read(t.Context(), request, 0, 1024)
	if err != nil || len(first) != 1024 || total < 65<<20 {
		t.Fatal(total, err)
	}
	other := request
	other.Source.Tool.Sequence = 2
	other.LoadText = func(func(int) error) (string, error) { return "other document", nil }
	if _, _, _, err := c.Read(t.Context(), other, 0, 1024); err != nil {
		t.Fatal(err)
	}
	last, again, _, err := c.Read(t.Context(), request, total-1024, 1024)
	if err != nil || len(last) != 1024 || again != total || loads.Load() != 1 {
		t.Fatal("large document or another view forced full reload", loads.Load(), err)
	}
	if c.budget.Used() > content.DocumentStorageBytes {
		t.Fatal("cache exceeded shared disk budget")
	}
}

func TestCacheRejectsChangedMaskBetweenPages(t *testing.T) {
	c, request, _, vault := cacheFixture(t, &record.Event{Text: strings.Repeat("x", 128<<10) + "later-key"})
	_, _, token, err := c.Read(t.Context(), request, 0, 1024)
	if err != nil {
		t.Fatal(err)
	}
	request.Expected = token
	if err := vault.Remember("later-key"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := c.Read(t.Context(), request, 1024, 1024); faults.Code(err) != diagcatalog.Conflict {
		t.Fatal("pages mixed different masking revisions", err)
	}
}

func TestCacheWaitingReaderCanCancel(t *testing.T) {
	c, request, _, _ := cacheFixture(t, &record.Event{Text: "visible"})
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	load := request.Load
	request.Load = func(reserve func(int) error) (server.DetailOriginal, error) {
		close(entered)
		<-release
		return load(reserve)
	}
	go func() { _, _, _, err := c.Read(t.Context(), request, 0, 1024); done <- err }()
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, _, err := c.Read(ctx, request, 0, 1024)
	close(release)
	if cause := <-done; cause != nil {
		t.Fatal(cause)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
