//go:build !server

// Purpose: Keep an untrusted proxy or a forged local hostname from acquiring local privileges.
// Pattern: Full HTTP authorization boundary using controlled socket metadata.
// Usage: go test ./internal/serverapi -run LocalLaunch
// Related: internal/serverapi/ui_local.go, internal/runtime/launch/tickets.go.
package serverapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/launch"
)

func localTestRequest(r *http.Request, port int) *http.Request {
	r.RemoteAddr = "127.0.0.1:3000"
	return r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}))
}

func TestLocalConnectionsUseTheBoundEndpoint(t *testing.T) {
	for _, host := range []string{"localhost:8000", "[::1]:8000", "127.0.0.1:8000", "localhost:8001", "test.localhost:8000"} {
		r := httptest.NewRequest(http.MethodGet, "http://"+host+"/ui/", nil)
		r.RemoteAddr = "[::1]:5000"
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv6loopback, Port: 8000}))
		if localUI(r) != (host == "localhost:8000" || host == "[::1]:8000") {
			t.Error(host)
		}
	}
}

func TestLocalLaunchRequiresDirectConnectionAndProof(t *testing.T) {
	f := newFixture(t, nil, 1)
	var tickets launch.Tickets
	f.api.ClaimLaunch = tickets.Claim
	tr := nativeTransport(t, f, "sse")
	if err := tr.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	const origin = "http://localhost:8787"
	_, ticket, _ := strings.Cut(tickets.URL(origin, false), "#launch=")
	post := func(route, auth string, cookie *http.Cookie, modify func(*http.Request)) *httptest.ResponseRecorder {
		r := localTestRequest(httptest.NewRequestWithContext(t.Context(), "POST", origin+route, strings.NewReader(`{"capabilities":{}}`)), 8787)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Meca-UI", "1")
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if auth != "" {
			r.Header.Set("Authorization", "Launch "+auth)
		}
		if modify != nil {
			modify(r)
		}
		w := httptest.NewRecorder()
		tr.ServeHTTP(w, r)
		return w
	}
	const login = "/v1/ui/login"
	if post(login, "", nil, nil).Code != 401 {
		t.Fatal("address alone authenticated a client")
	}
	for _, forge := range []func(*http.Request){
		func(r *http.Request) { r.RemoteAddr = "192.0.2.10:2000" },
		func(r *http.Request) { r.Header.Set("Forwarded", "for=127.0.0.1") },
		func(r *http.Request) { r.Header.Set("X-Forwarded-For", "127.0.0.1") },
		func(r *http.Request) { r.Header.Del("Origin") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
		func(r *http.Request) { r.Header.Set("X-Real-Ip", "127.0.0.1") },
		func(r *http.Request) { r.Header.Add("Authorization", "Launch "+ticket) },
		func(r *http.Request) { r.Header.Add("Origin", origin) },
		func(r *http.Request) { r.Header.Del("X-Meca-UI") },
		func(r *http.Request) { r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr).IP = net.IPv4zero },
		func(r *http.Request) { r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr).Port++ },
	} {
		w := post(login, ticket, nil, forge)
		if w.Code < 400 || len(w.Result().Cookies()) != 0 {
			t.Fatalf("accepted forged handoff: %d", w.Code)
		}
	}
	w := post(login, ticket, nil, nil)
	if w.Code != 204 || len(w.Result().Cookies()) != 1 {
		t.Fatal("local WebUI did not get a browser session", w.Code)
	}
	cookie := w.Result().Cookies()[0]
	if cookie.MaxAge <= 0 || post("/v1/command", "", cookie, nil).Code != 200 {
		t.Fatal("local browser did not receive ordinary access")
	}
	if post("/v1/command", "", cookie, func(r *http.Request) { r.RemoteAddr = "192.0.2.1:5000" }).Code != 401 {
		t.Fatal("non-local reuse")
	}
}
