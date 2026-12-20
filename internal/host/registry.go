// Purpose: Own one app connection and bounded replayable delivery without durable execution scheduling.
// Pattern: Mutex-owned connection state with cancellable readers.
// Usage: Server composition owns Registry; adapters borrow individual calls.
// Related: internal/host/calls.go, internal/host/catalog.go, internal/host/delivery.go.
package host

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Registry struct {
	mu             sync.Mutex
	effects        chan struct{}
	done           chan struct{}
	connection     Connection
	registration   Registration
	closed         bool
	changed        chan struct{}
	pending        map[string]*Call
	recent         map[string][][32]byte
	order          []string
	events         []Envelope
	cursor         uint64
	bytes          int
	subscribed     bool
	everSubscribed bool
}

func New() *Registry {
	return &Registry{effects: make(chan struct{}, 1), done: make(chan struct{}), pending: make(map[string]*Call), recent: make(map[string][][32]byte)}
}

func (r *Registry) wake() {
	if r.changed != nil {
		close(r.changed)
		r.changed = nil
	}
}

func (r *Registry) Register(value Registration) (Connection, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return Connection{}, err
	}
	if err := checkRegistration(value, len(body)); err != nil {
		return Connection{}, err
	}
	var owned Registration
	if err := json.Unmarshal(body, &owned); err != nil {
		return Connection{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return Connection{}, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	if value.Key != "" && value.Key == r.registration.Key {
		a, _ := json.Marshal(r.registration)
		if bytes.Equal(a, body) {
			return r.connection, nil
		}
		return Connection{}, fault.New(diag.Conflict, diag.HostConflict)
	}
	if r.connection.ID != "" && value.Replace != r.connection.ID || r.connection.ID == "" && value.Replace != "" {
		return Connection{}, fault.New(diag.Conflict, diag.HostConflict)
	}
	if r.registration.App == value.App && r.registration.Version == value.Version {
		old, next := r.registration, value
		old.Replace = ""
		old.Key = ""
		next.Key = ""
		next.Replace = ""
		a, _ := json.Marshal(old)
		b, _ := json.Marshal(next)
		if !bytes.Equal(a, b) {
			return Connection{}, fault.New(diag.Conflict, diag.HostConflict)
		}
	}
	if len(r.pending) > 0 {
		return Connection{}, fault.New(diag.Conflict, diag.HostConflict)
	}
	r.pending = make(map[string]*Call)
	r.recent = make(map[string][][32]byte)
	r.order, r.events, r.bytes, r.subscribed = nil, nil, 0, false
	r.everSubscribed = false
	r.registration = owned
	r.connection = Connection{ID: "host_" + rand.Text(), Protocol: Protocol, App: value.App, Version: value.Version, MaxCalls: MaxCalls, MaxPayloadBytes: MaxPayloadBytes, MaxEventBytes: MaxEventBytes}
	r.wake()
	return r.connection, nil
}
func (r *Registry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	close(r.done)
	r.connection = Connection{}
	for _, c := range r.pending {
		c.err = fault.New(diag.Unavailable, diag.HostUnavailable)
		c.responses = nil
		c.hashes = nil
	}
	r.events, r.order, r.registration = nil, nil, Registration{}
	r.pending, r.recent, r.bytes = nil, nil, 0
	r.wake()
}

// Subscribe fences concurrent event consumers; detachment never reruns a delivered call.
func (r *Registry) Subscribe(id string) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || id == "" || id != r.connection.ID {
		return nil, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	if r.subscribed {
		return nil, fault.New(diag.Conflict, diag.HostConflict)
	}
	r.subscribed = true
	r.everSubscribed = true
	return sync.OnceFunc(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.connection.ID == id {
			r.subscribed = false
			for _, call := range r.pending {
				if !call.done {
					call.disconnected = true
				}
			}
			r.wake()
		}
	}), nil
}
func (r *Registry) Connected() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.closed && r.subscribed
}

func (r *Registry) Current(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.closed && id != "" && r.connection.ID == id
}
