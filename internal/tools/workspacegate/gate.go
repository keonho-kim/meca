// Purpose: Serialize overlapping file effects and unrestricted subprocesses with cancellable ownership.
// Pattern: Cohort leases with FIFO admission among conflicting scopes.
// Usage: Scoped Single workers bind a directory for file changes. Shell processes use the broad lease.
// Related: internal/tools/local/prepare.go, internal/tools/local/process/command_start.go.
package workspacegate

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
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
	waiting []*waiter
}
type holder struct {
	actor   *admission.Actor
	command *admission.Contention
}
type lease struct {
	cohort  string
	id      uint64
	gate    *Gate
	closed  bool
	paths   []string
	holders map[holder]int
	changed chan struct{}
}
type waiter struct {
	cohort string
	owner  *lease
	actor  *admission.Actor
	done   chan struct{}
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
		l.wake()
	})
}
func (l *lease) watch() <-chan struct{} {
	if l.changed == nil {
		l.changed = make(chan struct{})
	}
	return l.changed
}

func (l *lease) wake() {
	if l.changed != nil {
		close(l.changed)
		l.changed = nil
	}
}

func Bound(ctx context.Context) bool { return ctx.Value(key{}) != nil }

func Acquire(ctx context.Context) (func(), error) {
	return AcquireShared(ctx, "")
}

// AcquireShared allows independent observations of one external resource to
// hold the same broad workspace exclusion. Empty keys are always exclusive.
func AcquireShared(ctx context.Context, group string) (func(), error) {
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
	actor := admission.Current(ctx)
	var ticket *waiter
	var waiting time.Time
	var yield chan struct{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if l.closed {
			return nil, context.Canceled
		}
		active, prior := g.blocker(l, ticket, group)
		if active == nil && prior == nil {
			if ticket != nil {
				diagnostics.Phase(ctx, "workspace_wait", waiting)
			}
			if len(l.holders) == 0 {
				l.cohort = group
			}
			return l.acquire(holder{actor, admission.Owner(ctx)}), nil
		}

		fresh := ticket == nil
		if fresh {
			waiting = time.Now()
			ticket = &waiter{cohort: group, owner: l, actor: actor, done: make(chan struct{})}
			g.waiting = append(g.waiting, ticket)
			defer func() {
				i := slices.Index(g.waiting, ticket)
				g.waiting = slices.Delete(g.waiting, i, i+1)
				close(ticket.done)
			}()
			yield = make(chan struct{}, 1)
		}
		// Wait for the directly preceding claim, never a global broadcast.
		// Rebinding or closing this cohort must still wake its own waiters.
		own := l.watch()
		var first [1]*admission.Wait
		edges := first[:0]
		var changed <-chan struct{}
		var ownerID uint64
		if prior != nil {
			ownerID, changed = prior.owner.id, prior.done
			edges = append(edges, admission.WorkspaceWait(ctx, prior.actor, nil, yield))
		} else {
			ownerID, changed = active.id, active.watch()
			for h := range active.holders {
				edges = append(edges, admission.WorkspaceWait(ctx, h.actor, h.command, yield))
			}
		}
		if err := l.wait(ctx, ownerID, fresh, edges, own, changed, yield); err != nil {
			return nil, err
		}
	}
}

// Return with the gate locked even if a progress callback aborts the request.
// Retire the old edges before registering against a new blocking holder.
func (l *lease) wait(ctx context.Context, ownerID uint64, fresh bool, edges []*admission.Wait, own, changed, yield <-chan struct{}) error {
	l.gate.mu.Unlock()
	defer l.gate.mu.Lock()
	defer func() {
		for _, e := range edges {
			e.Close()
		}
		// A holder change can race a cycle notification. The next owner
		// gets a fresh graph traversal, even when we reuse the signal channel.
		select {
		case <-yield:
		default:
		}
	}()
	if fresh {
		admission.Waiting(ctx, "workspace")
		diagnostics.Log(ctx, catalog.WorkspaceWait, "component", "workspace", "lease_id", l.id, "owner_id", ownerID)
	}
	select {
	case <-ctx.Done():
	case <-own:
	case <-changed:
	case <-yield:
		if ctx.Err() == nil {
			return fault.New(catalog.TeamWorkConflict, catalog.ResourceCycle)
		}
	}
	return ctx.Err()
}

func (l *lease) acquire(h holder) func() {
	g := l.gate
	if g.owners == nil {
		g.owners = make(map[*lease]struct{})
	}
	if l.holders == nil {
		l.holders = make(map[holder]int)
	}
	g.owners[l] = struct{}{}
	l.holders[h]++
	if l.holders[h] == 1 {
		l.wake()
	}
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		l.holders[h]--
		if l.holders[h] == 0 {
			delete(l.holders, h)
			if len(l.holders) == 0 {
				delete(g.owners, l)
			}
			l.wake()
		}
	})
}

func (g *Gate) blocker(owner *lease, ticket *waiter, group string) (*lease, *waiter) {
	if len(owner.holders) > 0 {
		// Another peer in this task may still be using shared access.
		// It must finish before the task can switch to an exclusive effect.
		if owner.cohort != "" && owner.cohort != group {
			return owner, nil
		}
		return nil, nil
	}
	n := len(g.waiting)
	if ticket != nil {
		n = slices.Index(g.waiting, ticket)
	}
	for i := n - 1; i >= 0; i-- {
		prior := g.waiting[i]
		if (group == "" || group != prior.cohort) && overlaps(owner.paths, prior.owner.paths) {
			return nil, prior
		}
	}
	for active := range g.owners {
		if (group == "" || group != active.cohort) && overlaps(owner.paths, active.paths) {
			return active, nil
		}
	}
	return nil, nil
}

// BindPaths has already validated canonical absolute Unix paths.
func contains(root, path string) bool {
	return root == path || len(root) < len(path) && strings.HasPrefix(path, root) &&
		(len(root) == 1 || path[len(root)] == filepath.Separator)
}

func overlaps(first, second []string) bool {
	if len(first) == 0 || len(second) == 0 {
		return true
	}
	for _, a := range first {
		for _, b := range second {
			if contains(a, b) || contains(b, a) {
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
