// Purpose: Verify projection reuse, invalidation and concurrent reads.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/serverapi.
// Related: internal/serverapi/event_cache.go.
package serverapi

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/config/credentials"
)

func TestEventProjectionRevisionDuringDelivery(t *testing.T) {
	for _, observers := range []int{1, 2} {
		t.Run(fmt.Sprint(observers), func(t *testing.T) {
			vault := &credentials.Vault{}
			api := &API{RedactionVersion: vault.RedactionVersion}
			api.Redact = func(text string) string {
				masked := vault.Redact(text)
				if text == "later-secret" {
					if err := vault.Remember(text); err != nil {
						t.Fatal(err)
					}
				}
				return masked
			}
			for range observers {
				defer api.events.observe()()
			}
			value := server.Event{Cursor: "epoch:1", Record: record.Event{Kind: "progress", Text: "later-secret"}}
			if got := api.projectEvent(value).GetEvent().GetMessage().GetText(); got != "[redacted]" {
				t.Fatal("binary delivery missed a credential registered during projection")
			}
		})
	}
}

func TestEventProjectionLateEncodingAndEviction(t *testing.T) {
	api := &API{RedactionVersion: func() int { return 1 }}
	defer api.events.observe()()
	defer api.events.observe()()
	event := func(i int) server.Event {
		return server.Event{Cursor: fmt.Sprintf("epoch:%03d", i), Record: record.Event{Kind: "progress", Text: strings.Repeat("x", 16<<10)}}
	}
	oldest, next := api.projectEvent(event(0)), api.projectEvent(event(1))
	for i := 2; i < 60; i++ {
		api.projectEvent(event(i))
	}
	if api.projectEvent(event(1)) != next {
		t.Fatal("projection evicted before reaching the budget")
	}
	if _, err := api.notificationJSON(oldest); err != nil {
		t.Fatal(err)
	}
	if api.projectEvent(event(0)) != oldest || api.projectEvent(event(1)) == next || api.events.bytes > projectionBytes {
		t.Fatal("late encoding failed to protect its entry or evict the next oldest")
	}
	if api.projectEvent(event(0)) == oldest {
		t.Fatal("late encoding changed the original eviction order")
	}
}

func TestEventProjectionCacheRevisionAndRelease(t *testing.T) {
	vault := &credentials.Vault{}

	api := &API{Redact: vault.Redact, RedactionVersion: vault.RedactionVersion}
	first, second := api.events.observe(), api.events.observe()
	defer second()
	event := server.Event{Cursor: "epoch:1", Record: record.Event{Kind: "progress", Text: "later-secret"}}
	notification := api.projectEvent(event)
	encoded, err := api.notificationJSON(notification)
	if err != nil || !bytes.Contains(encoded, []byte("later-secret")) {
		t.Fatal("event missing before credential registration", err)
	}
	if err := vault.Remember("later-secret"); err != nil {
		t.Fatal(err)
	}
	masked, err := api.notificationJSON(api.projectEvent(event))
	if err != nil || bytes.Contains(masked, []byte("later-secret")) {
		t.Fatal("old cache crossed credential revision", err)
	}
	if event.Record.Text != "later-secret" {
		t.Fatal("cache changed the shared replay record")
	}
	// Another observer has already advanced the registry. A detached old
	// notification must still be re-masked rather than trusting that registry.
	masked, err = api.notificationJSON(notification)
	if err != nil || bytes.Contains(masked, []byte("later-secret")) {
		t.Fatal("detached projection crossed credential revision", err)
	}
	first()
	if api.events.bytes != 0 || len(api.events.values) != 0 {
		t.Fatal("last shared observer retained event encodings")
	}
}

func TestEventProjectionIndependent(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	api := &API{RedactionVersion: func() int { return 0 }, Redact: func(value string) string {
		if value == "blocked" {
			once.Do(func() { close(started); <-release })
		}
		return value
	}}
	defer api.events.observe()()
	defer api.events.observe()()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		api.projectEvent(server.Event{Cursor: "epoch:1", Record: record.Event{Kind: "progress", Text: "blocked"}})
	}()
	<-started
	other := make(chan struct{})
	go func() {
		defer close(other)
		api.projectEvent(server.Event{Cursor: "epoch:2", Record: record.Event{Kind: "progress", Text: "independent"}})
	}()
	select {
	case <-other:
	case <-time.After(time.Second):
		close(release)
		<-finished
		<-other
		t.Fatal("unrelated event held behind the global projection lock")
	}
	close(release)
	<-finished
}
