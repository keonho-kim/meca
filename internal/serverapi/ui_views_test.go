//go:build !server

// Purpose: Exercise live GUI previews across local authentication and task teardown.
// Pattern: Transport behavior over a real, scoped producer.
// Usage: go test ./internal/serverapi -run TestLocalViews
// Related: internal/serverapi/ui_views.go, internal/runtime/surface/registry.go.
package serverapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func TestLocalViews(t *testing.T) {
	f := newFixture(t, nil, 1)
	f.api.Views = &surface.Registry{}
	tr := nativeTransport(t, f, "sse")
	if err := tr.enableUI(http.NotFoundHandler()); err != nil {
		t.Fatal(err)
	}
	observer := surface.Observer{Registry: f.api.Views, Workspace: "a"}
	ctx := surface.WithConversation(surface.WithName(t.Context(), "Aria"), "room")
	released := 0
	view := observer.Attach(ctx, "desktop", func(context.Context, *surface.Source) (surface.Frame, error) {
		return surface.Frame{PNG: []byte("fixture"), Release: func() { released++ }}, nil
	})
	cookie := loginUI(t, tr, "localhost:8787")
	request := func(session, id, digest string, local bool) *httptest.ResponseRecorder {
		r := localTestRequest(httptest.NewRequestWithContext(ctx, "POST", "http://localhost:8787/v1/ui/views", strings.NewReader(`{"workspace":"a","session":"`+session+`","id":"`+id+`"}`)), 8787)
		r.Header.Set("Origin", "http://localhost:8787")
		r.Header.Set("X-Meca-UI", "1")
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Meca-Frame", digest)
		if !local {
			r.Header.Set("Via", "proxy")
		}
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		tr.ServeHTTP(w, r)
		return w
	}
	if reply := request("room", "", "", true); reply.Code != 200 || !strings.Contains(reply.Body.String(), "Aria") {
		t.Fatal(reply.Code, reply.Body)
	}
	if request("room", view.ID, "", false).Code != 403 || request("other", view.ID, "", true).Code != 404 {
		t.Fatal("escaped local or session boundary")
	}
	png := request("room", view.ID, "", true)
	if png.Body.String() != "fixture" || request("room", view.ID, png.Header().Get("X-Meca-Frame"), true).Code != 204 || released != 2 {
		t.Fatal(png.Code, released)
	}
	view.Detach()
	if request("room", view.ID, "", true).Code != 404 {
		t.Fatal("view survived cleanup")
	}
}
