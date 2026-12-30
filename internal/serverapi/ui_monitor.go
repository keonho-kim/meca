//go:build !server

// Purpose: Serve the app-wide, read-only gallery only to authenticated native windows.
// Pattern: Explicit local commands with bounded frame admission and opaque source IDs.
// Usage: Wails windows use POST /v1/ui/monitor. Web browsers retain conversation-scoped views.
// Related: internal/serverapi/ui_views.go, internal/desktop/monitor/room.go.
package serverapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"
)

func (t *Transport) monitorHandler() http.HandlerFunc {
	// A full-size frame can hold up to 16 MiB. Keep room captures independent
	// of model and tool capacity and never retain a frame after its response.
	slots := make(chan struct{}, 2)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		session := t.browserSession(r)
		if session == nil || !session.native || !localUI(r) || !sameOrigin(r) || r.Header.Get("X-Meca-UI") != "1" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		var req struct {
			Action  string `json:"action"`
			ID      string `json:"id"`
			Enabled *bool  `json:"enabled"`
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
		if err != nil || decodeExactJSON(body, &req) != nil || (req.Action == "capture") != (req.ID != "") || (req.Action == "configure") != (req.Enabled != nil) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		room := t.api.Monitor
		switch req.Action {
		case "open":
			room.Open()
			w.WriteHeader(http.StatusNoContent)
		case "list":
			var after uint64
			if value := r.Header.Get("X-Meca-Views"); value != "" {
				after, err = strconv.ParseUint(value, 10, 64)
				if err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			defer cancel()
			views, revision := t.api.Views.RoomViews(ctx, after)
			w.Header().Set("X-Meca-Views", strconv.FormatUint(revision, 10))
			if views == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			_, lang := t.api.Service.ServerSettings()
			w.Header().Set("X-Meca-Language", lang)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(views)
		case "capture":
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-r.Context().Done():
				return
			}
			writeFrame(w, r, t.api.Views.RoomCapture(req.ID))
		case "status", "configure":
			var enabled bool
			if req.Enabled != nil {
				enabled = *req.Enabled
				err = room.Set(r.Context(), enabled)
			} else {
				enabled, err = room.Enabled()
			}
			if err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(enabled)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}
}
