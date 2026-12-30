// Purpose: Verify repeated native opens and browser crashes release admission and temporary resources.
// Pattern: Opt-in isolated process lifecycle integration.
// Usage: Set explicit native binary paths and run TestNativeBrowserLifetime.
// Related: internal/tools/browser/session.go, internal/tools/browser/native_test.go.
package browser

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestNativeBrowserLifetime(t *testing.T) {
	s := nativeSession(t, func(text string) string { return text })
	testCtx := nativeTestContext(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><body>Lifetime fixture</body></html>"))
	}))
	defer server.Close()

	for cycle := range 8 {
		if _, err := s.Run(testCtx, Request{Action: "open", URL: server.URL}, ""); err != nil {
			t.Fatal(err)
		}
		work, sockets := s.work, s.sockets
		if cycle == 3 {
			root, err := os.ReadFile(filepath.Join(s.sockets, s.name+".pid"))
			if err != nil {
				t.Fatal(err)
			}
			parent, err := strconv.Atoi(strings.TrimSpace(string(root)))
			if err != nil || parent <= 0 {
				t.Fatal("missing native fixture PID")
			}
			closeTestChrome(t, parent)
		}
		if err := s.Close(t.Context()); err != nil {
			t.Fatal("close after cycle", cycle, err)
		}
		for _, path := range []string{work, sockets} {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("retained resources", path, err)
			}
		}
	}
	slots, err := browserCapacity()
	if err != nil || slots.InUse() != 0 {
		t.Fatal("lifecycle leaked admission", err)
	}
}
