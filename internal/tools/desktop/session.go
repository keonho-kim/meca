// Purpose: Own one private application workflow from first observation through final release.
// Pattern: Lazy executor-scoped session with cancellable admission and deterministic teardown.
// Usage: Local tools pass only validated actions and canonical launch paths.
// Related: internal/tools/desktop/windows.go, internal/tools/local/desktop.go.
package desktop

import (
	"context"
	"errors"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

type Request struct {
	Action, Path, Target, Value, Direction string
	Recheck                                func() (string, error)
}

func (r Request) checkPath() error {
	if r.Recheck != nil {
		actual, err := r.Recheck()
		if err != nil {
			return err
		}
		if actual != r.Path {
			return fault.Errorf(diag.DesktopPath)
		}
	}
	return nil
}

type Result struct {
	Windows   []Item `json:"windows,omitempty"`
	Window    string `json:"window,omitempty"`
	Text      string `json:"text,omitempty"`
	Busy      bool   `json:"busy,omitempty"`
	Untrusted bool   `json:"untrusted"`
}
type Session struct {
	state, base, mode string
	observer          surface.Observer
	redact            func(string) string
	gate              chan struct{}
	env               *environment
	release           func()
	id                string
	window            window
	lease             *os.File
	view              *surface.Source
	positions         map[string]bounds
	point             bounds
}

func New(state, base string, redact func(string) string, observer surface.Observer) *Session {
	mode := os.Getenv("MECA_DESKTOP")
	if mode == "off" || state == "" || distribution.target == "" {
		return nil
	}
	if info, err := os.Lstat(filepath.Join(directory(state), helperName)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if mode == "" {
		switch runtime.GOOS {
		case "windows":
			mode = "win32"
		case "linux":
			mode = "xvfb"
		default:
			mode = "project"
		}
	}
	return &Session{state: state, base: base, mode: mode, redact: redact, observer: observer, gate: make(chan struct{}, 1)}
}

var capacity = sync.OnceValues(func() (*surface.Pool, error) {
	n := 3
	if raw := os.Getenv("MECA_DESKTOP_MAX_SESSIONS"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			return nil, fault.Errorf(diag.DesktopCapacity)
		}
		n = v
	}
	if strings.HasPrefix(os.Getenv("MECA_DESKTOP"), "macos:") {
		n = min(n, 2)
	}
	return surface.NewPool("desktop", n), nil
})

func (s *Session) open(ctx context.Context) (err error) {
	slots, err := capacity()
	if err != nil {
		return err
	}
	s.release, err = slots.Acquire(ctx, nil, true)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.closeLocked())
		}
	}()
	// Verify the launched version after queueing. A waiter may span an update.
	if err = verify(directory(s.state)); err != nil {
		return fault.Errorf(diag.DesktopHelperMissing)
	}
	if high, cause := processmemory.Pressure(); cause != nil {
		return cause
	} else if high {
		return fault.New(diag.ResourceExhausted, diag.BrowserMemoryPressure)
	}
	dir, err := os.MkdirTemp(s.base, "desktop-")
	if err != nil {
		return err
	}
	s.env = &environment{dir: dir, helper: filepath.Join(directory(s.state), helperName), mode: s.mode}
	if err = s.env.init(ctx); err != nil {
		return err
	}
	// Never launch a host app that this macOS caller cannot inspect.
	if runtime.GOOS == "darwin" && s.env.guest == "" {
		var permissions struct{ Accessibility struct{ State string } }
		if err = s.env.invoke(ctx, s.env.command(ctx, "permissions"), "permissions", &permissions); err != nil {
			return err
		}
		if permissions.Accessibility.State != "granted" {
			return fault.Errorf(diag.DesktopDenied)
		}
	}
	name := surface.Name(ctx)
	var start struct {
		ID string `json:"session_id"`
	}
	if err = s.env.invoke(ctx, s.env.command(ctx, "session", "start", "--name", name, "--no-trace"), "session", &start); err != nil {
		return err
	}
	if start.ID == "" {
		return fault.Errorf(diag.DesktopUnavailable)
	}
	s.id = start.ID
	// Only visible native sessions need a native overlay. Private views draw
	// their own cursor outside the captured content.
	if s.env.desktopName == "" && (s.mode == "host" || s.mode == "project") && os.Getenv("MECA_DESKTOP_CURSOR") != "off" {
		hash := fnv.New32a()
		_, _ = hash.Write([]byte(name))
		palette := [...]string{"#247CFF", "#E24D72", "#0D968B", "#9A63DB", "#D7851E"}
		_ = s.call(ctx, nil, "cursor-overlay", "enable", "--label", name, "--accent", palette[hash.Sum32()%uint32(len(palette))])
	}
	return ctx.Err()
}

func (s *Session) Run(ctx context.Context, r Request) (out Result, err error) {
	if s == nil {
		return out, fault.Errorf(diag.DesktopUnavailable)
	}
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	if r.Action == "close" {
		return out, s.closeLocked()
	}
	if r.Action == "launch" && (r.Path == "" || strings.HasPrefix(s.mode, "macos:") && !strings.HasSuffix(r.Path, ".app")) {
		return out, fault.Errorf(diag.DesktopPath)
	}
	if s.env == nil {
		if r.Action != "launch" && !(s.mode == "host" && r.Action == "windows") {
			return out, fault.Errorf(diag.DesktopPath)
		}
		if err = s.open(ctx); err != nil {
			if errors.Is(err, surface.Busy) {
				return Result{Busy: true}, nil
			}
			return out, err
		}
	}
	defer func() {
		if ctx.Err() != nil {
			err = errors.Join(err, s.closeLocked())
		}
	}()
	out.Untrusted = true
	switch r.Action {
	case "launch":
		if s.env.pid != 0 || s.lease != nil {
			return out, fault.Errorf(diag.DesktopPath)
		}
		if err = r.checkPath(); err != nil {
			return out, errors.Join(err, s.closeLocked())
		}
		if err = s.env.launch(ctx, r.Path); err != nil {
			return out, errors.Join(err, s.closeLocked())
		}
		if claimed, cause := s.claim(window{PID: s.env.pid}); !claimed {
			return Result{Busy: cause == nil}, errors.Join(cause, s.closeLocked())
		}
		out.Windows, err = s.list(ctx, true)
	case "windows":
		out.Windows, err = s.list(ctx, false)
	case "snapshot":
		out.Window, out.Text, out.Busy, err = s.snapshot(ctx, r.Target)
	default:
		if s.window.ID == "" {
			return out, fault.Errorf(diag.DesktopTarget)
		}
		err = s.interact(ctx, r)
		out.Window = s.window.ID
	}
	return out, err
}

func (s *Session) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	// An already cancelled request can still release an uncontended session.
	select {
	case s.gate <- struct{}{}:
	default:
		select {
		case s.gate <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	defer func() { <-s.gate }()
	return s.closeLocked()
}

func (s *Session) closeLocked() error {
	s.view.Detach()
	var err error
	if s.id != "" {
		err = s.finish()
	}
	if s.env != nil {
		err = errors.Join(err, s.env.close())
	}
	if s.lease != nil {
		err = errors.Join(err, s.releaseClaim())
	}
	if s.release != nil {
		s.release()
	}
	s.id, s.window, s.point = "", window{}, bounds{}
	s.positions, s.lease, s.env, s.release, s.view = nil, nil, nil, nil, nil
	return err
}
