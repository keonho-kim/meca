//go:build !server

// Purpose: Verify anonymous browser session checks do not issue protected commands or weaken authentication.
// Pattern: Browser authentication lifecycle contract tests.
// Usage: go test ./internal/serverapi -run TestUIBrowserSessionStatus.
// Related: internal/serverapi/ui_auth.go, internal/serverapi/security.go.
package serverapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUIBrowserSessionStatus(t *testing.T) {
	f := newFixture(t, nil)
	transport := nativeTransport(t, f, "sse")
	if err := transport.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	check := func(cookie *http.Cookie, want bool) {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), "GET", "http://localhost:8787/v1/ui/session", nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		transport.ServeHTTP(w, r)
		var result struct {
			Authenticated bool `json:"authenticated"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || result.Authenticated != want {
			t.Fatalf("browser session status: code=%d authenticated=%v decode=%v", w.Code, result.Authenticated, err)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("browser session status was cacheable")
		}
	}
	check(nil, false)
	check(&http.Cookie{Name: browserCookieName(httptest.NewRequest("GET", "http://localhost:8787/v1/ui/session", nil)), Value: "expired-browser-session-credential"}, false)
	check(loginUI(t, transport, "localhost:8787"), true)
}

func TestUIBrowserCookiesSeparateServerPorts(t *testing.T) {
	f := newFixture(t, nil)
	transport, err := newTransport(t.Context(), f.api, "sse", testToken, []string{"localhost:8787", "localhost:8788"}, []string{"https://viewer.example"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(transport.Close)
	if err := transport.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	transport.handler.(*http.ServeMux).HandleFunc("GET /v1/test-session", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	first, second := loginUI(t, transport, "localhost:8787"), loginUI(t, transport, "localhost:8788")
	if first.Name == second.Name {
		t.Fatal("different server ports overwrite the same browser cookie")
	}
	// An allowed CORS client supplies its own credential. Only the issuing
	// browser origin can reuse a cookie for commands and private reads.
	for _, tc := range []struct {
		name, host, origin, auth string
		duplicate                bool
		want                     int
	}{
		{"issued", "localhost:8787", "", "", false, 200},
		{"other listener", "localhost:8788", "", "", false, 401},
		{"explicit rejected credential", "localhost:8787", "", "Bearer invalid", false, 401},
		{"ambiguous cookie", "localhost:8787", "", "", true, 401},
		{"external cookie", "localhost:8787", "https://viewer.example", "", false, 401},
		{"external bearer", "localhost:8787", "https://viewer.example", "Bearer " + testToken, false, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/v1/test-session", nil)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.auth != "" {
				r.Header.Set("Authorization", tc.auth)
			}
			r.AddCookie(&http.Cookie{Name: browserCookieName(r), Value: first.Value})
			if tc.duplicate {
				r.AddCookie(first)
			}
			w := httptest.NewRecorder()
			transport.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func loginUI(t *testing.T, transport *Transport, authority string) *http.Cookie {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+authority+"/v1/ui/login", nil)
	r.Header.Set("Authorization", "Bearer "+testToken)
	r.Header.Set("Origin", "http://"+authority)
	r.Header.Set("X-Meca-UI", "1")
	w := httptest.NewRecorder()
	transport.ServeHTTP(w, r)
	if w.Code != 204 || len(w.Result().Cookies()) != 1 {
		t.Fatal("failed browser login", w.Code)
	}
	return w.Result().Cookies()[0]
}
