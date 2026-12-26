// Purpose: Share immutable masked event projections and JSON across simultaneous observers.
// Pattern: Bounded observer-lifetime cache with per-event computation ownership.
// Usage: Transports reuse cursor projections without holding the registry lock during encoding.
// Related: internal/serverapi/watch.go, internal/serverapi/http.go, internal/serverapi/projection.go.
package serverapi

import (
	"slices"
	"sync"

	"github.com/keonho-kim/meca/internal/commands/server"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const projectionBytes = 1 << 20

type projectedEvent struct {
	project, encode sync.Once
	value           *v1.Notification
	json            []byte
	err             error
	bytes           int
}

type eventProjectionCache struct {
	mu                        sync.Mutex
	observers, version, bytes int
	order                     []string
	values                    map[string]*projectedEvent
}

func (c *eventProjectionCache) clearLocked() {
	c.values, c.order, c.bytes = nil, nil, 0
}

func (c *eventProjectionCache) observe() func() {
	c.mu.Lock()
	c.observers++
	c.mu.Unlock()
	return sync.OnceFunc(func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.observers--
		if c.observers < 2 {
			c.clearLocked()
		}
	})
}

func (a *API) projectEvent(value server.Event) *v1.Notification {
	c := &a.events
	c.mu.Lock()
	version := a.redactionVersion()
	if c.version != version {
		c.clearLocked()
		c.version = version
	}
	var entry *projectedEvent
	if c.observers > 1 && a.RedactionVersion != nil && value.Cursor != "" {
		entry = c.values[value.Cursor]
		if entry == nil {
			if c.values == nil {
				c.values = make(map[string]*projectedEvent)
			}
			entry = &projectedEvent{}
			c.values[value.Cursor] = entry
			c.order = append(c.order, value.Cursor)
			c.chargeLocked(value.Cursor, 1024)
		}
	}
	c.mu.Unlock()
	build := func() *v1.Notification {
		notification := &v1.Notification{Body: &v1.Notification_Event{Event: event(value)}}
		a.sanitize(notification)
		return notification
	}
	var result *v1.Notification
	if entry != nil {
		entry.project.Do(func() {
			notification := build()
			size := proto.Size(notification) + 1024
			c.mu.Lock()
			entry.value = notification
			if c.values[value.Cursor] == entry {
				c.chargeLocked(value.Cursor, size)
			}
			c.mu.Unlock()
		})
		result = entry.value
	} else {
		result = build()
	}
	// Binary observers use the notification directly, without the JSON check.
	if !a.projectionCurrent(version) {
		return build()
	}
	return result
}

// Encoding may finish out of order. Keep the event being charged and evict
// from the front, skipping it if a late encoder is charging the oldest entry.
func (c *eventProjectionCache) chargeLocked(cursor string, size int) {
	if size > projectionBytes {
		c.removeLocked(slices.Index(c.order, cursor))
		return
	}
	entry := c.values[cursor]
	c.bytes += size - entry.bytes
	entry.bytes = size
	for len(c.order) > 128 || c.bytes > projectionBytes {
		i := 0
		if c.order[0] == cursor {
			i++
		}
		c.removeLocked(i)
	}
}

func (c *eventProjectionCache) removeLocked(i int) {
	cursor := c.order[i]
	c.bytes -= c.values[cursor].bytes
	delete(c.values, cursor)
	// Only an oversized individual event can require shifting more than one key.
	copy(c.order[1:i+1], c.order[:i])
	c.order[0] = ""
	c.order = c.order[1:]
}

func (a *API) redactionVersion() int {
	if a.RedactionVersion == nil {
		return 0
	}
	return a.RedactionVersion()
}

// A revision can change while another observer owns projection or encoding.
// Forget superseded entries without dropping a newer observer's work.
func (a *API) projectionCurrent(version int) bool {
	if a.redactionVersion() == version {
		return true
	}
	c := &a.events
	c.mu.Lock()
	if c.version == version {
		c.clearLocked()
	}
	c.mu.Unlock()
	return false
}

func (a *API) notificationJSON(value *v1.Notification) ([]byte, error) {
	c := &a.events
	cursor := notificationCursor(value)
	c.mu.Lock()
	version := a.redactionVersion()
	entry := c.values[cursor]
	if c.version != version || entry != nil && entry.value != value {
		entry = nil
	}
	c.mu.Unlock()
	if entry == nil {
		// A detached projection may predate a credential revision even after a
		// different observer has already refreshed the registry's version.
		if a.Redact != nil {
			value = proto.Clone(value).(*v1.Notification)
			a.sanitize(value)
		}
		return protojson.Marshal(value)
	}
	entry.encode.Do(func() {
		entry.json, entry.err = protojson.Marshal(value)
		c.mu.Lock()
		if c.values[cursor] == entry && entry.err == nil {
			c.chargeLocked(cursor, entry.bytes+len(entry.json))
		}
		c.mu.Unlock()
	})
	if !a.projectionCurrent(version) {
		value = proto.Clone(value).(*v1.Notification)
		a.sanitize(value)
		return protojson.Marshal(value)
	}
	return entry.json, entry.err
}
