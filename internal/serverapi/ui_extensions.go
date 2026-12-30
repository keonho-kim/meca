//go:build !server

// Purpose: Limit extension installation and permission guidance to trusted desktop windows.
// Pattern: Session-scoped commands with no caller-selected executable, path or download URL.
// Usage: POST /v1/ui/extensions after the one-use app ticket exchange.
// Related: internal/serverapi/ui_auth.go, internal/commands/extensions/manager.go.
package serverapi

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/keonho-kim/meca/internal/commands/extensions"
)

func (t *Transport) uiExtensions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session := t.browserSession(r)
	if session == nil || !session.native || !localUI(r) || !sameOrigin(r) || r.Header.Get("X-Meca-UI") != "1" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var req extensions.Request
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	if err != nil || decodeExactJSON(body, &req) != nil || !req.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	result, err := t.api.Extensions.Run(r.Context(), req)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
