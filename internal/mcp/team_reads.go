// Purpose: Give equal peers one observation of the same authorized HTTP read.
// Pattern: Request-owned rendezvous with bounded, masked first-read results.
// Usage: Team binds peers individually. Runtime enters after connection admission.
// Related: internal/mcp/admission.go, internal/mcp/pages.go, internal/commands/teamrequest/peer.go.
package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"
	"sync"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Bound retained responses independently of each participant’s context.
const teamReadMemory = 32 << 10

// TeamReads belongs to exactly one team.Run, including a delegated Team.
type TeamReads struct {
	mu    sync.Mutex
	reads map[readKey]*observation
	used  int
}

type peerKey struct{}
type participant struct {
	team      *TeamReads
	direction func() (<-chan struct{}, error)
}

func (t *TeamReads) WithPeer(ctx context.Context, direction func() (<-chan struct{}, error)) context.Context {
	return context.WithValue(ctx, peerKey{}, participant{t, direction})
}

type readKey struct {
	catalog   *byte
	direction <-chan struct{}
	mask      int
	digest    [32]byte
}

type maskedResult []byte
type observation struct {
	ready   chan struct{}
	readers map[string]bool
	body    maskedResult
}

func (d *discovery) readVersion(name string) *byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.reads[name] {
		return nil
	}
	return d.version
}

// Compare the whole request, including the tool name. Preserve number
// spellings instead of decoding arbitrary IDs through float64.
func (c *connection) readKey(q Request) (readKey, string) {
	var p struct {
		Name string
		Meta json.RawMessage `json:"_meta"`
	}
	if json.Unmarshal(q.Params, &p) != nil || len(p.Meta) != 0 {
		return readKey{}, ""
	}
	version := c.discovery.readVersion(p.Name)
	if version == nil {
		return readKey{}, ""
	}
	body := jsontext.Value(q.Params).Clone()
	if body.Format(jsontext.ReorderRawObjects(true)) != nil {
		return readKey{}, ""
	}
	return readKey{catalog: version, digest: sha256.Sum256(body)}, p.Name
}

// Bound retained bytes, including a conservative charge for each reader and entry.
const entryCost, readerCost = 256, 96

func (t *TeamReads) drop(key readKey, obs *observation) {
	delete(t.reads, key)
	t.used -= entryCost + readerCost*len(obs.readers) + len(obs.body)
}

// The owner never holds the lock over I/O. A peer's first call can join;
// a repeat or an explicit independent check goes back to the server.
func (t *TeamReads) join(key readKey, session string, fresh bool) (*observation, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	current := t.reads[key]
	if current != nil && (fresh || current.readers[session]) {
		t.drop(key, current)
		current = nil
	}
	if fresh {
		return nil, false
	}
	if current != nil {
		if t.used+readerCost > teamReadMemory {
			return nil, false
		}
		t.used += readerCost
		current.readers[session] = true
		return current, false
	}
	if !t.room(entryCost + readerCost) {
		return nil, false
	}
	if t.reads == nil {
		t.reads = make(map[readKey]*observation)
	}
	obs := &observation{ready: make(chan struct{}), readers: map[string]bool{session: true}}
	t.reads[key] = obs
	t.used += entryCost + readerCost
	return obs, true
}

// In a long task, completed observations can yield to later ones. In-flight
// requests keep their rendezvous until the owner reports an outcome.
func (t *TeamReads) room(size int) bool {
	if t.used+size <= teamReadMemory {
		return true
	}
	if size > teamReadMemory {
		return false
	}
	for key, obs := range t.reads {
		if obs.body != nil {
			t.drop(key, obs)
		}
	}
	return t.used+size <= teamReadMemory
}

func (t *TeamReads) publish(key readKey, obs *observation, data maskedResult) {
	t.mu.Lock()
	defer t.mu.Unlock()
	defer close(obs.ready)
	if t.reads[key] != obs {
		return
	}
	if len(data) == 0 || !t.room(len(data)) {
		t.drop(key, obs)
		return
	}
	obs.body = bytes.Clone(data)
	t.used += len(data)
}

func (r *Runtime) invokeForPeer(ctx context.Context, c *connection, e entry, q Request, clock *inputClock) (any, error) {
	peer, ok := ctx.Value(peerKey{}).(participant)
	session := tool.SessionID(ctx)
	if !ok || session == "" || q.Action != "tools/call" || e.Transport != "http" || e.Sampling || c.oauth {
		return invoke(ctx, c, q, clock.token)
	}
	key, name := c.readKey(q)
	if key.catalog == nil {
		return invoke(ctx, c, q, clock.token)
	}
	direction, err := peer.direction()
	if err != nil {
		return nil, err
	}
	key.direction = direction
	key.mask = r.vault.RedactionVersion()
	obs, owner := peer.team.join(key, session, q.Fresh)
	if obs == nil {
		return invoke(ctx, c, q, clock.token)
	}
	if !owner {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-direction:
			return nil, fault.NewInstructionChanged()
		case <-obs.ready:
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := r.lookup(e.Server, false); err != nil {
			return nil, err
		}
		if c.discovery.readVersion(name) != key.catalog {
			return nil, stale()
		}
		if current, err := peer.direction(); err != nil {
			return nil, err
		} else if current != direction {
			return nil, fault.NewInstructionChanged()
		}
		if len(obs.body) == 0 || r.vault.RedactionVersion() != key.mask {
			return invoke(ctx, c, q, clock.token)
		}
		// Reused data is a masked SDK CallToolResult object. Keep the server's
		// content and metadata intact and give this caller an independent copy.
		out := make(maskedResult, 0, len(obs.body)+16)
		out = append(out, `{"reused":true,`...)
		return append(out, obs.body[1:]...), nil
	}
	var shared maskedResult
	defer func() { peer.team.publish(key, obs, shared) }()
	value, err := invoke(ctx, c, q, clock.token)
	result, complete := value.(*sdk.CallToolResult)
	if err != nil || !complete || result == nil || result.IsError || result.NeedsInput() || ctx.Err() != nil {
		return value, err
	}
	r.mu.Lock()
	private := clock.interactive || c.retired
	r.mu.Unlock()
	if private {
		return value, nil
	}
	data, err := r.encode(q.Action, result)
	if err != nil {
		return nil, err
	}
	if len(data) > 2 && data[0] == '{' && r.vault.RedactionVersion() == key.mask {
		shared = maskedResult(data)
	}
	return maskedResult(data), nil
}
