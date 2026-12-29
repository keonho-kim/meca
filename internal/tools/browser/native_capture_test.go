// Purpose: Verify oversized native browser output is rejected while browser shutdown remains available.
// Pattern: Opt-in native integration of capture admission and cleanup.
// Usage: Set MECA_BROWSER_NATIVE_AGENT and MECA_BROWSER_EXECUTABLE, then run TestNativeBrowserCaptureLimit.
// Related: internal/tools/browser/capture.go, internal/tools/browser/capture_test.go.
package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

func TestNativeBrowserCaptureLimit(t *testing.T) {
	s := nativeSession(t, func(text string) string { return text })
	testCtx := nativeTestContext(t)
	body := `<html><body><pre>` + strings.Repeat("bounded line\n", maxCapture/13+2048) + `</pre></body></html>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, body)
	}))
	defer server.Close()

	if _, err := s.Run(testCtx, Request{Action: "open", URL: server.URL}, ""); err != nil {
		t.Fatal(err)
	}
	_, err := s.Run(testCtx, Request{View: "text", Selector: "pre"}, s.Current())
	if fault.Code(err) != string(diag.ResourceExhausted) {
		t.Fatal("oversized output bypassed capture admission", err)
	}
	if len(s.results) != 0 {
		t.Fatal("oversized result retained")
	}
	work, sockets := s.work, s.sockets
	blocker := processmemory.NewPayloadLease()
	defer blocker.Close()
	if err := blocker.Resize(int(processmemory.PayloadBytes)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal("memory saturation prevented shutdown", err)
	}
	for _, path := range []string{work, sockets} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("capture failure retained artifacts", path, err)
		}
	}
}
