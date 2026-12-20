//go:build !server

// Purpose: Verify browser-only multiplexing and authentication lifetime on the default SSE server.
// Pattern: Real HTTP/WebSocket contract with bounded waits and joined fixture shutdown.
// Usage: go test -race ./internal/serverapi -run TestUIObserver.
// Related: internal/serverapi/ui_observer.go, internal/serverapi/browser_sessions.go.
package serverapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"google.golang.org/protobuf/proto"
)

func TestUIObserverSharesSocketAndRevokesWithCookie(t *testing.T) {
	f := newFixture(t, nil, 1)
	transport := nativeTransport(t, f, "sse")
	if err := transport.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(transport)
	defer server.Close()
	address, _ := url.Parse(server.URL)
	transport.hosts[address.Host] = true
	request, _ := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/v1/ui/login", nil)
	request.Header.Set("Authorization", "Bearer "+testToken)
	request.Header.Set("Origin", server.URL)
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatal(response.StatusCode)
	}
	cookie := response.Cookies()[0]
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	headers := make(http.Header)
	headers.Set("Origin", server.URL)
	headers.Set("Cookie", cookie.String())
	conn, _, err := websocket.Dial(ctx, "ws://"+address.Host+"/v1/ui/events", &websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	for id, target := range map[string]string{"conversation": "/v1/events", "files": "/v1/files/events?path=" + url.QueryEscape(f.project)} {
		body, _ := json.Marshal(uiWatchFrame{ID: id, URL: target})
		if err := conn.Write(ctx, websocket.MessageText, body); err != nil {
			t.Fatal(err)
		}
	}
	seen := map[string]bool{}
	for len(seen) < 2 {
		kind, body, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var frame v1.ObserverBatch
		if kind != websocket.MessageBinary || proto.Unmarshal(body, &frame) != nil || frame.Error != nil {
			t.Fatal("invalid subscription frame", frame.Error)
		}
		if frame.Change == nil && len(frame.Messages) == 0 {
			continue
		}
		seen[frame.Id] = true
	}
	probe, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/v1/ui/session", nil)
	probe.AddCookie(cookie)
	response, err = server.Client().Do(probe)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal(response.StatusCode)
	}
	logout, _ := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/ui/logout", strings.NewReader(""))
	logout.AddCookie(cookie)
	logout.Header.Set("Origin", server.URL)
	logout.Header.Set("X-Meca-UI", "1")
	response, err = server.Client().Do(logout)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 204 {
		t.Fatal(response.StatusCode)
	}
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("revoked browser observer survived logout")
	}
}
