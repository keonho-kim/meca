// Purpose: Keep provider credentials scoped to the configured origin across HTTP redirects.
// Pattern: Loopback HTTP servers with synthetic provider responses.
// Usage: Run go test ./internal/provider/transport -run TestCredentialOrigin.
// Related: internal/provider/transport/client.go, internal/provider/transport/transport.go.
package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestCredentialOrigin(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("cross-origin request was sent")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer other.Close()
	for _, tc := range []struct {
		provider      connection.ProviderKind
		header, value string
	}{
		{connection.OpenAI, "Authorization", "Bearer test-only"},
		{connection.Claude, "X-Api-Key", "test-only"},
		{connection.Gemini, "X-Goog-Api-Key", "test-only"},
	} {
		t.Run(string(tc.provider), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(tc.header) != tc.value || r.Referer() != "" {
					t.Error("credential was lost or previous URL forwarded")
				}
				switch r.URL.Path {
				case "/start":
					http.Redirect(w, r, "/model", http.StatusTemporaryRedirect)
				case "/moved":
					http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
				default:
					w.WriteHeader(http.StatusNoContent)
				}
			}))
			defer srv.Close()
			client := New("test-only", tc.provider)
			defer client.Close()
			if _, err := client.NewRequest(t.Context(), http.MethodGet, "http://example.org/model", nil); err == nil {
				t.Fatal("accepted a cleartext remote credential")
			}
			for _, path := range []string{"/start", "/moved"} {
				req, err := client.NewRequest(t.Context(), http.MethodGet, srv.URL+path, nil)
				if err != nil {
					t.Fatal(err)
				}
				res, err := client.HTTP.Do(req)
				if res != nil {
					res.Body.Close()
				}
				if path == "/start" && (err != nil || res.StatusCode != http.StatusNoContent) || path == "/moved" && err == nil {
					t.Fatalf("redirect on %s: %v", path, err)
				}
			}
		})
	}
}
