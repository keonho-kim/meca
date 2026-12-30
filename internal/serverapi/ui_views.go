//go:build !server

// Purpose: Serve selected read-only previews exclusively to authenticated local viewers.
// Pattern: Scoped pull protocol with backpressure, no retained frames and no input proxy.
// Usage: The workspace viewer lists sources and requests one PNG at a time.
// Related: internal/runtime/surface/registry.go, internal/serverapi/ui_local.go.
package serverapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (t *Transport) liveViews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if t.api.Views == nil || !localUI(r) || !t.browserAuthenticated(r) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var req struct{ Workspace, Session, ID string }
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if err != nil || decodeExactJSON(body, &req) != nil || req.Workspace == "" || req.Session == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(t.api.Views.List(req.Workspace, req.Session))
		return
	}
	writeFrame(w, r, t.api.Views.Lookup(req.Workspace, req.Session, req.ID))
}

func writeFrame(w http.ResponseWriter, r *http.Request, read surface.Capture) {
	if read == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	frame, err := read(ctx)
	if frame.Release != nil {
		defer frame.Release()
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if len(frame.PNG) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if frame.Pointer {
		w.Header().Set("X-Meca-Pointer", strconv.FormatFloat(frame.X, 'f', 1, 64)+","+strconv.FormatFloat(frame.Y, 'f', 1, 64))
	}
	digest := sha256.Sum256(frame.PNG)
	tag := hex.EncodeToString(digest[:])
	w.Header().Set("X-Meca-Frame", tag)
	if r.Header.Get("X-Meca-Frame") == tag {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(frame.PNG)))
	_, _ = w.Write(frame.PNG)
}
