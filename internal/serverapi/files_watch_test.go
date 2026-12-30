// Purpose: Exercise authenticated, workspace-scoped file subscriptions and cancellation.
// Pattern: Equivalent SSE and RPC observers over a private loopback server.
// Usage: Run go test ./internal/serverapi -run TestFileWatch.
// Related: internal/serverapi/files_watch.go, internal/serverapi/request_scope.go.
package serverapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"github.com/keonho-kim/meca/internal/serverapi/gen/mecav1/mecav1connect"
)

func TestFileWatchSubscription(t *testing.T) {
	f := newFixture(t, idleGenerator)
	for _, kind := range []string{"sse", "connect"} {
		t.Run(kind, func(t *testing.T) {
			w := tlsWire(t, kind, f.api)
			ctx, cancel := context.WithCancel(deadline(t))
			defer cancel()
			change := new(v1.FileChange)
			if kind == "connect" {
				stream, err := mecav1connect.NewMecaServiceClient(w.rpc).WatchFiles(ctx, &v1.FileWatchRequest{Path: "."})
				if err != nil {
					t.Fatal(err)
				}
				defer stream.Close()
				change, err = stream.Receive()
				if err != nil {
					t.Fatal(err)
				}
			} else {
				stream, err := w.stream(ctx, "/v1/files/events?path=.", "")
				if err != nil {
					t.Fatal(err)
				}
				defer stream.close()
				if err := stream.read(change); err != nil {
					t.Fatal(err)
				}
			}
			if change.GetPath() != "." || !change.GetRefresh() || !change.GetRescan() {
				t.Fatalf("missing initial refresh: %v", change)
			}
			cancel()
		})
	}
}

func TestFileWatchWorkspaceAgreement(t *testing.T) {
	f := newFixture(t, idleGenerator)
	transport := nativeTransport(t, f, "sse")
	for _, path := range []string{
		"/v1/files/events?path=a&path=b",
		"/v1/files/events?workspace_id=other&path=.",
		"/v1/workspaces/other/tasks/job",
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost:8787"+path, nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("X-Meca-Workspace", "current")
		w := httptest.NewRecorder()
		transport.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("inconsistent scope %s: %d", path, w.Code)
		}
	}
}
