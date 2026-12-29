// Purpose: Issue one-use local entry links to a trusted UI launcher.
// Pattern: Process-scoped capability bound to an origin and a client type.
// Usage: Only the owner of the listener issues links. HTTP handlers can redeem them.
// Related: cmd/meca/server_ui.go, internal/serverapi/ui_local.go, webui/src/features/server-access/api/desktop.ts.
package launch

import (
	"crypto/rand"
	"crypto/sha256"
	"sync"
	"time"
)

type Tickets struct {
	mu      sync.Mutex
	pending map[[32]byte]grant
}

type grant struct {
	origin string
	native bool
	until  time.Time
}

// URL puts the ticket in the fragment so it never enters the HTTP request target.
func (t *Tickets) URL(origin string, native bool) string {
	key := rand.Text()
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if t.pending == nil {
		t.pending = make(map[[32]byte]grant)
	}
	for id, g := range t.pending {
		if !g.until.After(now) {
			delete(t.pending, id)
		}
	}
	t.pending[sha256.Sum256([]byte(key))] = grant{origin, native, now.Add(time.Minute)}
	return origin + "/ui/#launch=" + key
}

func (t *Tickets) Claim(origin, key string) (bool, bool) {
	id := sha256.Sum256([]byte(key))
	t.mu.Lock()
	defer t.mu.Unlock()
	g, ok := t.pending[id]
	if !ok || g.origin != origin {
		return false, false
	}
	delete(t.pending, id)
	return g.native, g.until.After(time.Now())
}
