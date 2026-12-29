//go:build !server

// Purpose: Protect native window access without breaking shared browser observation.
// Pattern: HTTP contract test.
// Usage: go test ./internal/serverapi -run Desktop
// Related: internal/serverapi/ui_auth.go, internal/serverapi/ui_desktop.go.
package serverapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDesktopLaunchScopes(t *testing.T) {
	f := newFixture(t, nil, 1)
	theme := "system"
	var opened string
	d := &Desktop{Theme: func() string { return theme }, SetTheme: func(value string) error { theme = value; return nil }, OpenLink: func(value string) error { opened = value; return nil }}
	f.api.Desktop = d
	transport := nativeTransport(t, f, "sse")
	if err := transport.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	const host = "http://localhost:8787"
	post := func(route, body, auth, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, host+"/v1/ui/"+route, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Meca-UI", "1")
		req.Header.Set("Authorization", auth)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		transport.ServeHTTP(w, req)
		return w
	}
	launch := func(native bool, cookie *http.Cookie) *http.Cookie {
		t.Helper()
		_, ticket, _ := strings.Cut(d.LaunchURL(host, native), "#launch=")
		auth := "Launch " + ticket
		if post("login", "", auth, "https://example.org", nil).Code != 403 {
			t.Fatal("foreign origin accepted")
		}
		w := post("login", "", auth, host, cookie)
		if w.Code != 204 || post("login", "", auth, host, nil).Code != 401 {
			t.Fatal("launch must succeed exactly once", w.Code)
		}
		cookies := w.Result().Cookies()
		if cookie != nil && len(cookies) == 0 {
			return cookie
		}
		if len(cookies) != 1 || !cookies[0].HttpOnly {
			t.Fatal("expected one private session")
		}
		return cookies[0]
	}
	app := launch(true, nil)
	browser := launch(false, nil)
	launch(true, app)
	change := func(c *http.Cookie, payload string) int { return post("desktop", payload, "", host, c).Code }
	if change(browser, `{"Theme":"dark"}`) != 403 || theme != "system" {
		t.Fatal("browser acquired native privileges")
	}
	if change(app, `{"theme":"dark"}`) != 204 || theme != "dark" {
		t.Fatal("second window disrupted the first")
	}
	if change(app, `{"link":"file:///tmp/private"}`) != 400 || opened != "" {
		t.Fatal("unsafe link opened")
	}
	if change(app, `{"link":"https://example.org/"}`) != 204 || opened != "https://example.org/" {
		t.Fatal("web link not dispatched")
	}
	if post("logout", "", "", host, app).Code != 204 || change(app, `{"theme":"light"}`) != 401 {
		t.Fatal("logout did not revoke access")
	}
}
