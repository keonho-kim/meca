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
func (s *browserSessions) issue(parent context.Context, seed, old string, native, local bool) (string, bool) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, session := range s.values {
		if session.expired(now) {
			s.revokeLocked(key)
		}
	}
	if old != "" {
		key := sha256.Sum256([]byte(old))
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
	s.values[sha256.Sum256([]byte(value))] = session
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
	cookie, err := r.Cookie(browserCookieName(r))
	if err != nil || len(cookie.Value) < 26 || len(cookie.Value) > 128 {
		return nil
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if !sameOrigin(r) || r.Header.Get("X-Meca-UI") != "1" {
			return nil
		}
	}
	key := sha256.Sum256([]byte(cookie.Value))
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
