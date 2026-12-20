// Purpose: Keep browser input bounded, non-shell and incapable of selecting unsafe helper flags.
// Pattern: Pure trust-boundary tests.
// Usage: go test ./internal/tools/browser -run TestRequest.
// Related: internal/tools/browser/request.go.
package browser

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"testing"
)

func TestRequestBoundaries(t *testing.T) {
	for _, r := range []Request{
		{Action: "open", URL: "file:///etc/passwd"}, {Action: "open", URL: "https://user:secret@example.com"}, {Action: "open", URL: "javascript:alert(1)"},
		{Action: "click", Target: "--cdp"}, {View: "snapshot", Selector: "--config"}, {Action: "press", Value: "--auto-connect"}, {Action: "select", Target: "#select", Value: "--profile"},
		{View: "snapshot", Depth: 13}, {View: "screenshot", Limit: 100}, {Action: "viewport", Width: 100000, Height: 900}, {Cursor: "result", Action: "click", Target: "#button"},
	} {
		if err := r.Validate(); err == nil {
			t.Fatalf("unsafe request accepted: %+v", r)
		}
	}
	fill := Request{Action: "fill", Target: "#input", Value: "--profile /private"}
	if err := fill.Validate(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fill.args(), []string{"fill", "#input", "--", "--profile /private"}) {
		t.Fatal("fill can inject helper flags", fill.args())
	}
}

func TestLocalPreview(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.Mkdir("public", 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"private.html", "public/index.html", "public/site.css", "public/.private.html"} {
		if err = root.WriteFile(name, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = root.Symlink("../private.html", "public/linked.html"); err != nil {
		t.Fatal(err)
	}
	s := new(Session)
	defer s.stopPreview()
	address, err := s.previewURL(root, "public/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.visibleURL(address); got != "project:/public/index.html" {
		t.Fatalf("preview address: %s", got)
	}
	for file, want := range map[string]int{"index.html": 200, "site.css": 200, "linked.html": 404, ".private.html": 404, "../private.html": 404} {
		location, err := url.JoinPath(address, "..", file)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.Get(location)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != want || want == 200 && string(body) != "public/"+file {
			t.Fatalf("%s: status %d, %v", file, response.StatusCode, err)
		}
	}
	s.stopPreview()
	if resp, err := http.Get(address); err == nil {
		resp.Body.Close()
		t.Fatal("preview still accessible after closing")
	}
}
