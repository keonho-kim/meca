// Purpose: Serialize overlapping file effects and unrestricted subprocesses with cancellable ownership.
// Pattern: Cohort leases with FIFO admission among conflicting scopes.
// Usage: Scoped Single workers bind a directory for file changes. Shell processes use the broad lease.
// Related: internal/tools/local/prepare.go, internal/tools/local/process/command_start.go.
package workspacegate

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/admission"
)

type key struct{}
type directoryKey struct{}
type Gate struct {
	mu      sync.Mutex
	owners  map[*lease]struct{}
	next    uint64
	changed chan struct{}
	waiting []*waiter
}
type lease struct {
	actors   map[*admission.Actor]int
	id       uint64
	gate     *Gate
	closed   bool
	commands map[*admission.Contention]struct{}
	holds    int
	paths    []string
}
type waiter struct {
	owner *lease
	actor *admission.Actor
}

func Bind(ctx context.Context, gate *Gate) (context.Context, func()) {
	return BindPaths(ctx, gate, nil)
}

// BindPaths requires canonical absolute paths checked again at the effect boundary.
// Empty or invalid scopes reserve the whole filesystem, as unrestricted commands do.
func BindPaths(ctx context.Context, gate *Gate, paths []string) (context.Context, func()) {
	for _, path := range paths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			paths = nil
			break
		}
	}
	l := &lease{gate: gate, paths: slices.Clone(paths)}
	return context.WithValue(ctx, key{}, l), sync.OnceFunc(func() {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		l.closed = true
		delete(gate.owners, l)
		gate.wake()
	})
}
func (g *Gate) wake() {
	if g.changed != nil {
		close(g.changed)
		g.changed = nil
	}
}

func Bound(ctx context.Context) bool { return ctx.Value(key{}) != nil }

func Acquire(ctx context.Context) (func(), error) {
	l, ok := ctx.Value(key{}).(*lease)
	if !ok {
		return func() {}, nil
	}
	g := l.gate
	g.mu.Lock()
	defer g.mu.Unlock()
	if l.id == 0 {
		g.next++
		l.id = g.next
	}
	ticket := &waiter{owner: l, actor: admission.Current(ctx)}
	queued := false
	var waiting time.Time
	remove := func() {
		if queued {
			at := slices.Index(g.waiting, ticket)
			if at >= 0 {
				g.waiting = slices.Delete(g.waiting, at, at+1)
			}
			queued = false
			g.wake()
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			remove()
			return nil, err
		}
		if l.closed {
			remove()
			return nil, context.Canceled
		}
		blocker, prior := g.blocker(l, ticket)
		if blocker == nil {
			if queued {
				diagnostics.Phase(ctx, "workspace_wait", waiting)
			}
			remove()
			if g.owners == nil {
				g.owners = make(map[*lease]struct{})
			}
			g.owners[l] = struct{}{}
			l.holds++
			actor := admission.Current(ctx)
			if actor != nil {
				if l.actors == nil {
					l.actors = make(map[*admission.Actor]int)
				}
				l.actors[actor]++
			}
			owner := admission.Owner(ctx)
			if owner != nil {
				if l.commands == nil {
					l.commands = make(map[*admission.Contention]struct{})
				}
				l.commands[owner] = struct{}{}
			}
			return sync.OnceFunc(func() {
				g.mu.Lock()
				defer g.mu.Unlock()
				l.holds--
				if actor != nil {
					l.actors[actor]--
					if l.actors[actor] == 0 {
						delete(l.actors, actor)
					}
				}
				delete(l.commands, owner)
				if l.holds == 0 {
					delete(g.owners, l)
					g.wake()
				}
			}), nil
		}
		if !queued {
			g.waiting = append(g.waiting, ticket)
			queued = true
			waiting = time.Now()
			// Only log contention. No paths or command text leave the gate.
			g.mu.Unlock()
			admission.Waiting(ctx, "workspace")
			diagnostics.Log(ctx, catalog.WorkspaceWait, "component", "workspace", "lease_id", l.id, "owner_id", blocker.id)
			g.mu.Lock()
			continue
		}
		if g.changed == nil {
			g.changed = make(chan struct{})
		}
		changed := g.changed
		var waits []*admission.Wait
		yield := make(chan struct{}, 1)
		if prior != nil {
			waits = append(waits, admission.WorkspaceWait(ctx, prior, yield))
		}
		for actor := range blocker.actors {
			waits = append(waits, admission.WorkspaceWait(ctx, actor, yield))
		}
		g.mu.Unlock()
		cycle := false
		select {
		case <-ctx.Done():
		case <-changed:
		case <-yield:
			cycle = true
		}
		for _, w := range waits {
			w.Close()
		}
		g.mu.Lock()
		if cycle {
			remove()
			return nil, fault.New(catalog.TeamWorkConflict, catalog.ResourceCycle)
		}

	}
}

func (g *Gate) blocker(owner *lease, ticket *waiter) (*lease, *admission.Actor) {
	if _, held := g.owners[owner]; held {
		return nil, nil
	}
	for active := range g.owners {
		if overlaps(owner.paths, active.paths) {
			for command := range active.commands {
				command.Signal()
			}
			return active, nil
		}
	}
	for _, waiting := range g.waiting {
		if waiting == ticket {
			break
		}
		if overlaps(owner.paths, waiting.owner.paths) {
			return waiting.owner, waiting.actor
		}
	}
	return nil, nil
}

func overlaps(first, second []string) bool {
	if len(first) == 0 || len(second) == 0 {
		return true
	}
	for _, a := range first {
		for _, b := range second {
			relative, err := filepath.Rel(a, b)
			if err == nil && filepath.IsLocal(relative) {
				return true
			}
			relative, err = filepath.Rel(b, a)
			if err == nil && filepath.IsLocal(relative) {
				return true
			}
		}
	}
	return false
}

// Fork gives each worker independent ownership on the caller's gate.
func Fork(ctx context.Context, fallback *Gate) (context.Context, func()) {
	if owner, ok := ctx.Value(key{}).(*lease); ok {
		return Bind(ctx, owner.gate)
	}
	return Bind(ctx, fallback)
}

// BindDirectory keeps one reentrant file lease across a scoped worker's
// preparation wave. Commands continue to use the unrestricted lease.
func BindDirectory(ctx context.Context, directory string) (context.Context, func()) {
	owner, ok := ctx.Value(key{}).(*lease)
	if !ok {
		return ctx, func() {}
	}
	files, closeFiles := BindPaths(ctx, owner.gate, []string{directory})
	return context.WithValue(ctx, directoryKey{}, files.Value(key{})), closeFiles
}

func AcquireFile(ctx context.Context) (func(), error) {
	if files, ok := ctx.Value(directoryKey{}).(*lease); ok {
		ctx = context.WithValue(ctx, key{}, files)
	}
	return Acquire(ctx)
}
