//go:build !server

// Purpose: Issue bounded, expiring browser credentials without exposing the server bearer token.
// Pattern: Process-owned HTTP session adapter.
// Usage: EnableUI mounts explicit login/logout and cookie authentication.
// Related: internal/serverapi/security.go, internal/serverapi/transport.go.
package serverapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

const uiCookie = "meca_ui"
const uiLifetime = 8 * time.Hour

func browserCookieName(r *http.Request) string {
	identity := sha256.Sum256([]byte(strings.ToLower(r.Host)))
	return uiCookie + "_" + hex.EncodeToString(identity[:6])
}

func (t *Transport) enableUI(handler http.Handler) error {
	seed := rand.Text()
	if t.api.Remember != nil {
		if err := t.api.Remember(seed); err != nil {
			return err
		}
	}
	t.ui.seed = seed
	t.ui.handler = handler
	t.ui.sessions = &browserSessions{values: make(map[[32]byte]*browserSession)}
	mux := t.handler.(*http.ServeMux)
	mux.HandleFunc("GET /ui/mcp-frame", mcpFrame)
	mux.Handle("GET /ui/", handler)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/ui/", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("POST /v1/ui/login", t.uiLogin)
	if t.api.Desktop != nil {
		mux.HandleFunc("POST /v1/ui/desktop", t.desktopAction)
		if t.api.Monitor != nil && t.api.Views != nil && t.api.Views == t.api.Monitor.Registry() {
			mux.HandleFunc("POST /v1/ui/monitor", t.monitorHandler())
		}
		if t.api.Extensions != nil {
			mux.HandleFunc("POST /v1/ui/extensions", t.uiExtensions)
		}
	}
	mux.HandleFunc("POST /v1/ui/pick-folder", t.pickFolder)
	mux.HandleFunc("POST /v1/ui/logout", t.uiLogout)
	mux.HandleFunc("GET /v1/ui/session", t.uiSession)
	mux.HandleFunc("GET /v1/ui/events", t.uiObserver)
	mux.HandleFunc("POST /v1/ui/thumbnail", t.uiThumbnail)
	mux.HandleFunc("POST /v1/ui/views", t.liveViews)
	return nil
}

func (t *Transport) uiSession(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	buildID := ""
	if build, ok := t.ui.handler.(interface{ BuildID() string }); ok {
		buildID = build.BuildID()
	}
	session := t.browserSession(r)
	var appearance string
	if session != nil && session.native {
		appearance = t.api.Desktop.Theme()
	}
	_ = json.NewEncoder(w).Encode(struct {
		Views         bool   `json:"views,omitempty"`
		DesktopTheme  string `json:"desktopTheme,omitempty"`
		Authenticated bool   `json:"authenticated"`
		BuildID       string `json:"buildId,omitempty"`
	}{Views: t.api.Views != nil && session != nil && localUI(r), DesktopTheme: appearance, Authenticated: session != nil, BuildID: buildID})
}

func markedUI(r *http.Request) bool {
	return len(r.Header.Values("X-Meca-UI")) == 1 && r.Header.Get("X-Meca-UI") == "1"
}

func (t *Transport) uiLogin(w http.ResponseWriter, r *http.Request) {
	native, ok := false, t.bearerAuthenticated(r)
	ticket, launch := strings.CutPrefix(r.Header.Get("Authorization"), "Launch ")
	if launch && len(r.Header.Values("Authorization")) == 1 && t.api.ClaimLaunch != nil && localUI(r) && sameOrigin(r) && markedUI(r) {
		native, ok = t.api.ClaimLaunch(requestOrigin(r), ticket)
		ok = ok && (!native || t.api.Desktop != nil)
	}
	if !ok {
		http.Error(w, diag.Text(diag.UIAuthRejected), http.StatusUnauthorized)
		return
	}
	var old string
	if c, err := r.Cookie(browserCookieName(r)); err == nil {
		old = c.Value
	}
	value, issued := t.ui.sessions.issue(t.ctx, browserOrigin(r), t.ui.seed, old, native, launch)
	if !issued {
		http.Error(w, diag.Text(diag.UIAuthCapacity), http.StatusTooManyRequests)
		return
	}
	if value != "" {
		age := int(uiLifetime.Seconds())
		if native {
			age = 0
		}
		writeUICookie(w, r, value, age)
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeUICookie(w http.ResponseWriter, r *http.Request, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: browserCookieName(r), Value: value, Path: "/v1", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (t *Transport) uiLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(browserCookieName(r)); err == nil {
		t.ui.sessions.mu.Lock()
		t.ui.sessions.revokeLocked(sessionKey(browserOrigin(r), cookie.Value))
		t.ui.sessions.mu.Unlock()
	}
	writeUICookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
