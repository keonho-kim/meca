// Purpose: Reconcile live agent surfaces and the user's automatic window preference.
// Pattern: One event consumer per native app, with no timer or capture worker.
// Usage: Only the Wails host supplies this room to its local API.
// Related: internal/runtime/surface/registry.go, internal/desktop/shell/monitor.go.
package monitor

import (
	"context"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

type Room struct {
	views           surface.Registry
	state           string
	changes, manual chan struct{}
}

func New(state string) *Room {
	changes := make(chan struct{}, 1)
	return &Room{views: surface.Registry{Changed: changes}, state: state, changes: changes, manual: make(chan struct{}, 1)}
}

func (r *Room) Registry() *surface.Registry { return &r.views }

func (r *Room) Enabled() (bool, error) {
	cfg, err := config.Load(r.state)
	return cfg.UI.MonitoringRoom, err
}

func (r *Room) Set(ctx context.Context, enabled bool) error {
	_, err := config.Update(ctx, r.state, func(cfg *config.Config) { cfg.UI.MonitoringRoom = enabled })
	if err == nil {
		select {
		case r.changes <- struct{}{}:
		default:
		}
	}
	return err
}

func (r *Room) Open() {
	select {
	case r.manual <- struct{}{}:
	default:
	}
}

type Action uint8

const (
	None Action = iota
	Show
	Focus
	Close
)

type activity struct {
	generation uint64
	enabled    bool
}

// Closing a window by hand suppresses further automatic opens in this burst.
// An explicit request still raises it without changing the saved preference.
func (a *activity) next(generation uint64, enabled, manual bool) Action {
	prior := *a
	*a = activity{generation, enabled}
	switch {
	case manual:
		return Focus
	case generation == 0 && prior.generation != 0 || !enabled && prior.enabled:
		return Close
	case generation != 0 && enabled && (!prior.enabled || generation != prior.generation):
		return Show
	default:
		return None
	}
}

// Only watch the configuration directory while work is visible. Atomic saves
// replace the file, so watching the file itself would lose subsequent updates.
func (r *Room) Run(ctx context.Context, dispatch func(Action)) {
	var a activity
	var watcher *fsnotify.Watcher
	var events <-chan fsnotify.Event
	var failures <-chan error
	stop := func() {
		if watcher != nil {
			_ = watcher.Close()
		}
		watcher, events, failures = nil, nil, nil
	}
	defer stop()
	for {
		manual := false
		select {
		case <-ctx.Done():
			return
		case <-r.manual:
			manual = true
		case <-r.changes:
		case ev, ok := <-events:
			if !ok {
				stop()
				continue
			}
			if filepath.Base(ev.Name) != config.Filename || !ev.Has(fsnotify.Create) && !ev.Has(fsnotify.Write) && !ev.Has(fsnotify.Rename) {
				continue
			}
		case _, ok := <-failures:
			if !ok {
				stop()
				continue
			}
		}
		generation := r.views.Active.Load()
		if generation == 0 {
			stop()
		} else if watcher == nil {
			if w, err := fsnotify.NewWatcher(); err == nil {
				if w.Add(r.state) == nil {
					watcher, events, failures = w, w.Events, w.Errors
				} else {
					_ = w.Close()
				}
			}
		}
		enabled, err := r.Enabled()
		if err != nil {
			enabled = false
		}
		if action := a.next(generation, enabled, manual); action != None && ctx.Err() == nil {
			dispatch(action)
		}
	}
}
