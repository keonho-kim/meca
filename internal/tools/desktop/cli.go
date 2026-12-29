// Purpose: Translate trusted structured operations to headless agent-desktop commands.
// Pattern: Bounded command adapter with opaque failures and no action retries.
// Usage: A session invokes the pinned helper in its own environment.
// Related: internal/tools/desktop/session.go, internal/tools/desktop/environment.go.
package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

func (e *environment) invoke(ctx context.Context, cmd *exec.Cmd, op string, out any) error {
	limit := 128 << 10
	if op == "snapshot" || op == "list-windows" {
		limit = 4 << 20
	}
	memory := processmemory.NewPayloadLease()
	defer memory.Close()
	if op != "session" && op != "sandbox" {
		if err := memory.Resize(limit * 3); err != nil {
			return err
		}
	}
	buf := &surface.Output{Limit: limit}
	cmd.Stdout = buf
	// Stderr may include the contents of the window. Never persist it.
	err := e.run(ctx, cmd)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if buf.Limited {
		return fault.Errorf(diag.DesktopLimit)
	}
	var envelope struct {
		OK    bool
		Data  any
		Error struct{ Code string }
	}
	if out == nil {
		out = &struct{}{}
	}
	envelope.Data = out
	if json.Unmarshal(buf.Bytes(), &envelope) != nil {
		if err != nil && !errors.As(err, new(*exec.ExitError)) {
			return err
		}
		return fault.Errorf(diag.DesktopFailure, op, "no valid response")
	}
	if !envelope.OK || err != nil {
		code := envelope.Error.Code
		if code == "PERM_DENIED" || code == "POLICY_DENIED" {
			return fault.Errorf(diag.DesktopDenied)
		}
		if code == "" || len(code) > 48 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ_0123456789") != "" {
			code = "failed"
		}
		return fault.Errorf(diag.DesktopFailure, op, code)
	}

	return nil
}

func (s *Session) call(ctx context.Context, out any, args ...string) error {
	cmd := s.env.command(ctx, append([]string{"--session", s.id}, args...)...)
	return s.env.invoke(ctx, cmd, args[0], out)
}

// On Windows the helper creates and secures a per-user interaction lease
// directory on its first effect. Coordinate that one initialization across
// both native agents and worker processes, never a complete UI workflow.
var interactionReady atomic.Bool

func (s *Session) interact(ctx context.Context, r Request) (err error) {
	if !s.validRef(r.Target) {
		return fault.Errorf(diag.DesktopTarget)
	}
	if runtime.GOOS == "windows" && !interactionReady.Load() {
		lock, cause := statefs.OpenLocked(ctx, filepath.Join(s.state, "desktop-runtime"))
		if cause != nil {
			return cause
		}
		if interactionReady.Load() {
			_ = lock.Close()
		} else {
			defer func() {
				if err == nil {
					interactionReady.Store(true)
				}
				_ = lock.Close()
			}()
		}
	}
	// The helper resolves a qualified ref against the observed process. A
	// private display has no other app owner. Host attachments additionally
	// check current window ownership before dispatching an effect.
	if s.mode == "host" || s.mode == "project" {
		if _, err := s.selectWindow(ctx, s.window.ID); err != nil {
			return err
		}
	}
	s.point = s.positions[r.Target]
	switch r.Action {
	case "fill":
		if s.env.guest != "" {
			return s.call(ctx, nil, "set-value", r.Target, "--", r.Value)
		}
		// Keep user input out of the process list, including leading hyphens.
		cmd := s.env.command(ctx, "--session", s.id, "set-value", r.Target, "--stdin")
		cmd.Stdin = strings.NewReader(r.Value)
		return s.env.invoke(ctx, cmd, "set-value", nil)
	case "scroll":
		return s.call(ctx, nil, "scroll", r.Target, "--direction", r.Direction)
	case "click", "check", "uncheck", "expand", "collapse", "scroll-to":
		return s.call(ctx, nil, r.Action, r.Target)
	}
	return fault.Errorf(diag.DesktopTarget)
}

func (s *Session) finish() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.env.invoke(ctx, s.env.command(ctx, "session", "end", s.id), "session", nil)
}
