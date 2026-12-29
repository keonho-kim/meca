// Purpose: Exchange short-lived, single-use launch tickets for ordinary UI sessions.
// Pattern: Process-scoped capability issuer.
// Usage: A desktop window or an explicitly opened browser consumes one launch.
// Related: internal/serverapi/ui_auth.go, webui/src/features/server-access/api/desktop.ts.
package serverapi

import (
	"crypto/rand"
	"sync"
	"time"
)

type Desktop struct {
	Theme    func() string
	SetTheme func(string) error
	OpenLink func(string) error
	Reveal   func(string) error
	mu       sync.Mutex
	tickets  map[string]launch
}

type launch struct {
	native bool
	until  time.Time
}

// LaunchURL excludes the ticket from the HTTP request target and referrer.
func (d *Desktop) LaunchURL(origin string, native bool) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if d.tickets == nil {
		d.tickets = make(map[string]launch)
	}
	for key, value := range d.tickets {
		if !value.until.After(now) {
			delete(d.tickets, key)
		}
	}
	key := rand.Text()
	d.tickets[key] = launch{native, now.Add(time.Minute)}
	return origin + "/ui/#launch=" + key
}
