// Purpose: Exercise real native browser actions, bounded observations, screenshots and isolation.
// Pattern: Opt-in local HTTP browser integration without user profiles or remote model calls.
// Usage: MECA_BROWSER_NATIVE_AGENT=/absolute/agent-browser MECA_BROWSER_EXECUTABLE=/absolute/chrome go test ./internal/tools/browser -run TestNative.
// Related: internal/tools/browser/session.go, internal/tools/browser/runtime/install.go.
package browser

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestNativeBrowser(t *testing.T) {
	session := nativeSession(t, func(s string) string { return strings.ReplaceAll(s, "SECRET", "MASKED") })
	var logs bytes.Buffer
	sink, err := diagnostics.New(diagnostics.Options{Writer: &logs, Level: slog.LevelDebug, Redact: func(s string) string { return s }})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
		if strings.Contains(logs.String(), "SECRET") || strings.Contains(logs.String(), "Browser fixture") {
			t.Error("private browser state in diagnostics")
		}
	}()
	testCtx := surface.WithConversation(diagnostics.WithSink(nativeTestContext(t), sink), "conversation")
	views := &surface.Registry{}
	session.Observe(surface.Observer{Registry: views, Workspace: "project"})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<html><head><title>Fixture</title></head><body><h1>Browser fixture</h1><input id="entry" aria-label="Entry"><button onclick="document.querySelector('#status').textContent=document.querySelector('#entry').value">Apply</button><p id="status">Ready</p><main>` + strings.Repeat(`<p>Bounded output 😀 paragraph</p>`, 800) + `</main></body></html>`))
	}))
	defer server.Close()

	invoke := func(r Request) Page {
		t.Helper()
		out, err := session.Run(testCtx, r, session.Current())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	invoke(Request{Action: "open", URL: server.URL})
	active := views.List("project", "conversation")
	if len(active) != 1 || views.Lookup("project", "elsewhere", active[0].ID) != nil {
		t.Fatal("invalid view ownership")
	}
	capture := views.Lookup("project", "conversation", active[0].ID)
	invoke(Request{Action: "fill", Target: "#entry", Value: "--cdp SECRET"})
	invoke(Request{Action: "click", Target: "button"})
	frame, err := capture(testCtx)
	if err != nil || len(frame.PNG) == 0 {
		t.Fatal("missing browser frame", err)
	}
	frame.Release()
	if !frame.Pointer || frame.X <= 0 || frame.Y <= 0 {
		t.Fatal("pointer not bound to clicked button", frame.Pointer, frame.X, frame.Y)
	}
	// Reopening the live location must preserve edits and scroll state.
	invoke(Request{Action: "open", URL: server.URL})
	out := invoke(Request{View: "text", Selector: "#status"})
	if !strings.Contains(out.Text, "MASKED") || strings.Contains(out.Text, "SECRET") {
		t.Fatal(out)
	}
	invoke(Request{View: "errors"})
	snapshot := invoke(Request{View: "snapshot"})
	if !strings.Contains(snapshot.Text, "Browser fixture") || !strings.Contains(snapshot.Text, "ref=") {
		t.Fatal(snapshot.Text)
	}
	unchanged := invoke(Request{View: "snapshot", Depth: 5})
	if !unchanged.Unchanged || unchanged.id != snapshot.id || unchanged.Text != "" {
		t.Fatal("unchanged native snapshot was replayed", unchanged)
	}
	invoke(Request{Action: "fill", Target: "#entry", Value: "Second status"})
	invoke(Request{Action: "click", Target: "button"})

	changed := invoke(Request{View: "snapshot"})
	if changed.Unchanged || !strings.Contains(changed.Text, "Second status") || changed.id == snapshot.id {
		t.Fatal("native snapshot failed to reflect changed state", changed)
	}
	// Request a deliberately small page. Without an explicit limit the
	// decision budget can fit the entire fixture.
	const pageLimit = 8192
	large := invoke(Request{View: "text", Selector: "main", Limit: pageLimit})
	if len(large.Text) > pageLimit || large.NextCursor == "" {
		t.Fatalf("browser page: %d bytes, continuation=%t", len(large.Text), large.NextCursor != "")
	}
	page := invoke(Request{Cursor: large.NextCursor, Limit: pageLimit})
	if page.Text == "" || page.NextCursor == large.NextCursor {
		t.Fatal(page)
	}
	image := invoke(Request{View: "screenshot"})
	defer image.Close()
	if len(image.Image) < 8 || string(image.Image[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatal("not a real PNG")
	}
	other := New(t.TempDir(), t.TempDir(), func(s string) string { return s }, nil, nil)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := other.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	other.prepare = session.prepare
	if _, err := other.Run(testCtx, Request{Action: "open", URL: server.URL}, ""); err != nil {
		t.Fatal(err)
	}
	independent, err := other.Run(testCtx, Request{View: "text", Selector: "#status"}, other.Current())
	if err != nil || independent.Text != "Ready" {
		t.Fatal("browser sessions shared state", independent, err)
	}
	if err := other.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	work, sockets := session.work, session.sockets
	invoke(Request{Action: "close"})
	for _, path := range []string{work, sockets} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("retained browser resources", path, err)
		}
	}
	if _, err := session.Run(testCtx, Request{Cursor: large.NextCursor}, ""); err == nil {
		t.Fatal("closed result remained readable")
	}
	invoke(Request{Action: "open", URL: server.URL})
	ctx, cancel := context.WithTimeout(testCtx, 150*time.Millisecond)
	defer cancel()
	_, err = session.Run(ctx, Request{Action: "wait", Target: "#never-exists"}, session.Current())
	if !errors.Is(err, context.DeadlineExceeded) || session.work != "" {
		t.Fatal("cancel did not close browser", err, session.work)
	}

}
