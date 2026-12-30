// Purpose: Reject untrusted Chrome metadata and downloads.
// Pattern: Deterministic official-URL HTTP fixtures.
// Usage: go test -race ./internal/tools/browser/runtime.
// Related: internal/tools/browser/runtime/stable.go, internal/tools/browser/runtime/managed.go.
package runtime

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type responseTransport func(*http.Request) (*http.Response, error)

func (f responseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestStableMetadataRejectsUntrustedSource(t *testing.T) {
	for _, body := range []string{
		`{"channels":{"Stable":{"version":"../1","downloads":{"chrome":[]}}}}`,
		`{"channels":{"Stable":{"version":"157.0.8103.78","downloads":{"chrome":[{"url":"https://evil.example/chrome.zip"}]}}}}`,
		`{"channels":{"Beta":{"version":"157.0.8103.78"}}}`, strings.Repeat("x", (1<<20)+1),
	} {
		client := &http.Client{Transport: responseTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
		})}
		if _, err := latestStable(t.Context(), client, "linux", "arm64"); err == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
}

func TestChromeRedirectCannotChangeSource(t *testing.T) {
	origin, _ := url.Parse("https://storage.googleapis.com/chrome-for-testing-public/157.0.8103.78/linux-arm64/chrome-linux-arm64.zip")
	for _, target := range []string{"https://evil.example/archive.zip", "http://storage.googleapis.com/archive.zip", origin.String() + "?alternate=1", "https://storage.googleapis.com/another-bucket/archive.zip"} {
		redirected, _ := url.Parse(target)
		if err := downloadClient.CheckRedirect(&http.Request{URL: redirected}, []*http.Request{{URL: origin}}); err == nil {
			t.Fatal("redirect escaped official archive", target)
		}
	}
}
