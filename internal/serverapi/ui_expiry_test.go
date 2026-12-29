//go:build !server

// Purpose: Verify observation cancellation on browser session expiry or revocation.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/serverapi.
// Related: internal/serverapi/browser_sessions.go, internal/serverapi/ui_auth.go, internal/serverapi/transport.go.
package serverapi

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestUIExpiryCancelsAdmittedObservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		value := strings.Repeat("x", 32)
		r := httptest.NewRequestWithContext(ctx, "GET", "http://localhost/v1/events", nil)
		r.AddCookie(&http.Cookie{Name: browserCookieName(r), Value: value})
		session := newBrowserSession(ctx, time.Now().Add(time.Minute))
		transport := &Transport{ui: uiState{sessions: &browserSessions{values: map[[32]byte]*browserSession{sha256.Sum256([]byte(value)): session}}}}
		bound, release, ok := transport.browserRequest(r)
		if !ok || bound.Context().Err() != nil {
			t.Fatal("valid session rejected")
		}
		defer release()
		time.Sleep(time.Minute)
		synctest.Wait()
		if bound.Context().Err() == nil || transport.browserAuthenticated(r) {
			t.Fatal("expired credential retained an observer")
		}
		if len(transport.ui.sessions.values) != 0 {
			t.Fatal("expired lookup retained credential")
		}
	})
}

func TestUIRevocationCancelsAdmittedObservation(t *testing.T) {
	f := newFixture(t, nil, 1)
	transport := nativeTransport(t, f, "sse")
	if err := transport.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	cookie := loginUI(t, transport, "localhost:8787")
	request := func(path string) *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "http://localhost:8787"+path, nil)
		r.Header.Set("Origin", "http://localhost:8787")
		r.Header.Set("X-Meca-UI", "1")
		r.AddCookie(cookie)
		return r
	}
	entered, finished := make(chan struct{}), make(chan struct{})
	transport.handler.(*http.ServeMux).HandleFunc("POST /v1/observe-test", func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done(); close(finished) })
	go transport.ServeHTTP(httptest.NewRecorder(), request("/v1/observe-test"))
	<-entered
	logout := httptest.NewRecorder()
	transport.ServeHTTP(logout, request("/v1/ui/logout"))
	if logout.Code != 204 {
		t.Fatal(logout.Code)
	}
	select {
	case <-finished:
	case <-deadline(t).Done():
		t.Fatal("revoked browser request is still observing")
	}
}
