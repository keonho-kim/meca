// Purpose: Verify explicit diagnostics run separately from model selection and preserve the selected model.
// Pattern: Worker lifecycle integration test with a local provider.
// Usage: go test ./internal/tui/session -run TestExplicitDiagnostic.
// Related: internal/tui/session/diagnostic.go, internal/provider/diagnostic/check.go.
package session

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestExplicitDiagnostic(t *testing.T) {
	a := fixture(t)
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Hello"},"finish_reason":"stop"}]}`)
	}))
	defer server.Close()
	connectFixture(t, a, server.URL, "arbitrary-alias")
	a.diagnoseModel()
	drainTask(t, a)
	if posts.Load() != 1 || a.work.state.active() || a.connection.selection.Model != "arbitrary-alias" || a.status != a.language.Text("Model connection diagnostics passed") {
		t.Fatalf("posts=%d selection=%+v status=%s", posts.Load(), a.connection.selection, a.status)
	}
}
