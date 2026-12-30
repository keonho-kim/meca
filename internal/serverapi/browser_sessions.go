//go:build !server

// Purpose: Bind browser credentials and their admitted HTTP observers to one expiring lifetime.
// Pattern: Process-owned authentication sessions with request-scoped cancellation.
// Usage: Login creates a session; logout, replacement, expiry and transport shutdown cancel observers.
// Related: internal/serverapi/ui_auth.go, internal/serverapi/security.go, internal/serverapi/transport.go.
package serverapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"net/http"
	"strings"
	"sync"
	"time"
)

type browserSession struct {
	native bool
	local  bool
	expiry time.Time
	ctx    context.Context
	cancel context.CancelFunc
}
type browserSessions struct {
	mu     sync.Mutex
	values map[[32]byte]*browserSession
}

// Cookie names keep listeners separate in the browser. Bind the grant itself
// to the issuing origin as well, including aliases on one listener.
func sessionKey(origin, token string) [32]byte {
	return sha256.Sum256([]byte(origin + "\x00" + token))
}

func browserOrigin(r *http.Request) string {
	return strings.ToLower(requestOrigin(r))
}

func newBrowserSession(parent context.Context, expiry time.Time) *browserSession {
	if expiry.IsZero() {
		ctx, cancel := context.WithCancel(parent)
		return &browserSession{native: true, ctx: ctx, cancel: cancel}
	}
	ctx, cancel := context.WithDeadline(parent, expiry)
	return &browserSession{expiry: expiry, ctx: ctx, cancel: cancel}
}

func (s *browserSession) expired(now time.Time) bool {
	return s.ctx.Err() != nil || !s.native && !s.expiry.After(now)
}

// Replace one browser grant under the same lock as capacity checks. Native
// windows share a cookie jar, so another window must not cancel live reads.
func (s *browserSessions) issue(parent context.Context, origin, seed, old string, native, local bool) (string, bool) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, session := range s.values {
		if session.expired(now) {
			s.revokeLocked(key)
		}
	}
	if old != "" {
		key := sessionKey(origin, old)
		if session := s.values[key]; local && session != nil && session.local && session.native == native {
			return "", true
		}
		s.revokeLocked(key)
	}
	if len(s.values) >= 64 {
		return "", false
	}
	expiry := time.Time{}
	if !native {
		expiry = now.Add(uiLifetime)
	}
	value := seed + "." + rand.Text()
	session := newBrowserSession(parent, expiry)
	session.local = local
	s.values[sessionKey(origin, value)] = session
	return value, true
}

// revokeLocked cancels admitted observers before removing their credential.
func (s *browserSessions) revokeLocked(key [32]byte) {
	if session := s.values[key]; session != nil {
		session.cancel()
		delete(s.values, key)
	}
}
func (t *Transport) browserSession(r *http.Request) *browserSession {
	if t.ui.sessions == nil {
		return nil
	}
	if len(r.Header.Values("Origin")) != 0 && !sameOrigin(r) {
		return nil
	}
	if sites := r.Header.Values("Sec-Fetch-Site"); len(sites) > 1 || len(sites) == 1 && sites[0] != "same-origin" && sites[0] != "none" {
		return nil
	}
	cookies := r.CookiesNamed(browserCookieName(r))
	if len(cookies) != 1 || len(cookies[0].Value) < 26 || len(cookies[0].Value) > 128 {
		return nil
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if !sameOrigin(r) || !markedUI(r) {
			return nil
		}
	}
	key := sessionKey(browserOrigin(r), cookies[0].Value)
	t.ui.sessions.mu.Lock()
	session := t.ui.sessions.values[key]
	if session != nil && session.expired(time.Now()) {
		t.ui.sessions.revokeLocked(key)
		session = nil
	}
	t.ui.sessions.mu.Unlock()
	if session != nil && session.local && !localUI(r) {
		return nil
	}
	return session
}
func (t *Transport) browserAuthenticated(r *http.Request) bool { return t.browserSession(r) != nil }

func (t *Transport) browserRequest(r *http.Request) (*http.Request, func(), bool) {
	session := t.browserSession(r)
	if session == nil {
		return r, func() {}, false
	}
	// Logout revokes its own cookie. Keep the acknowledgement writable.
	if r.URL.Path == "/v1/ui/logout" || r.URL.Path == "/v1/ui/login" {
		return r, func() {}, true
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(session.ctx, cancel)
	return r.WithContext(ctx), func() { stop(); cancel() }, true
}
