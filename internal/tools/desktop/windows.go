// Purpose: Bind action references to the selected application and latest accessible tree.
// Pattern: Process-instance validation and a cross-process application lease.
// Usage: The lease covers a whole workflow, including model decisions between actions.
// Related: internal/tools/desktop/session.go, internal/tools/desktop/view.go.
package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

type bounds struct{ X, Y, Width, Height float64 }
type window struct {
	ID, Title string
	PID       int
	App       string `json:"app_name"`
	Instance  string `json:"process_instance"`
	Minimized bool
	Bounds    bounds
}
type Item struct {
	ID    string `json:"id"`
	App   string `json:"app"`
	Title string `json:"title"`
}

func (s *Session) windows(ctx context.Context) ([]window, error) {
	var windows []window
	if err := s.call(ctx, &windows, "list-windows"); err != nil {
		return nil, err
	}
	out := windows[:0]
	for _, w := range windows {
		if w.ID == "" || w.PID <= 0 || w.Minimized || strings.HasPrefix(w.ID, "-") {
			continue
		}
		if s.env.pid != 0 && w.PID != s.env.pid {
			continue
		}
		if s.env.pid == 0 && s.mode != "host" {
			continue
		}
		if s.window.PID != 0 && (s.window.PID != w.PID || s.window.Instance != w.Instance) {
			continue
		}
		out = append(out, w)
	}
	return out, nil
}

func (s *Session) list(ctx context.Context, wait bool) ([]Item, error) {
	// An app may have started without exposing a window yet. Hand control
	// back after a short readiness probe, keeping the same application alive.
	until := time.Now().Add(2 * time.Second)
	for delay := 25 * time.Millisecond; ; delay = min(250*time.Millisecond, delay*2) {
		windows, err := s.windows(ctx)
		ready := !wait || time.Now().After(until)
		if err != nil && (ready || !fault.IsTransient(err)) {
			return nil, err
		}
		if len(windows) > 0 || ready {
			if s.env.pid != 0 && s.window.ID == "" && len(windows) == 1 {
				s.bindWindow(ctx, windows[0])
			}
			out := make([]Item, 0, len(windows))
			for _, w := range windows {
				out = append(out, Item{w.ID, s.redact(w.App), s.redact(w.Title)})
			}
			return out, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (s *Session) selectWindow(ctx context.Context, id string) (window, error) {
	windows, err := s.windows(ctx)
	if err != nil {
		return window{}, err
	}
	if id == "" {
		id = s.window.ID
	}
	if id == "" && len(windows) == 1 {
		id = windows[0].ID
	}
	for _, w := range windows {
		if w.ID == id {
			return w, nil
		}
	}
	return window{}, fault.Errorf(diag.DesktopWindow)
}

func (s *Session) claim(w window) (bool, error) {
	if s.lease != nil || s.env.guest != nil || s.mode == "xvfb" || s.mode == "win32" {
		return true, nil
	}
	// Recheck the locked file so an opener racing the previous release
	// cannot claim an obsolete inode.
	path := filepath.Join(s.state, "desktop-runtime", "app-"+strconv.Itoa(w.PID)+".lock")
	f, err := filemeta.OpenLeaf(nil, path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return false, err
	}
	if err = filemeta.Lock(f, true, false); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return false, nil
		}
		return false, err
	}
	locked, err := f.Stat()
	current, statErr := os.Lstat(path)
	if err != nil || statErr != nil || !locked.Mode().IsRegular() || !os.SameFile(locked, current) {
		_ = f.Close()
		return false, fault.Errorf(diag.DesktopWindow)
	}
	s.lease = f
	return true, nil
}

func (s *Session) releaseClaim() error {
	file := s.lease
	path := file.Name()
	if runtime.GOOS == "windows" {
		// An open handle prevents deletion on Windows. A waiting process
		// may have acquired the file by the time Close returns.
		err := file.Close()
		_ = os.Remove(path)
		return err
	}
	if owned, err := file.Stat(); err == nil {
		if now, err := os.Lstat(path); err == nil && os.SameFile(owned, now) {
			_ = os.Remove(path)
		}
	}
	return file.Close()
}

type node struct {
	Ref               string `json:"ref_id"`
	Role, Name, Value string
	States            []string
	Bounds            bounds
	Children          []node
}

func (s *Session) snapshot(ctx context.Context, target string) (string, string, bool, error) {
	// A failed refresh also invalidates references from the previous tree.
	s.positions = nil
	w, err := s.selectWindow(ctx, target)
	if err != nil {
		return "", "", false, err
	}
	ok, err := s.claim(w)
	if !ok {
		return "", "", err == nil, err
	}
	s.bindWindow(ctx, w)
	var snap struct {
		Tree     node
		Window   window
		Complete bool
	}
	if err = s.call(ctx, &snap, "snapshot", "--window-id", w.ID, "--include-bounds"); err != nil {
		return "", "", false, err
	}
	if snap.Window.ID != w.ID || snap.Window.PID != 0 && snap.Window.PID != w.PID ||
		snap.Window.Instance != "" && w.Instance != "" && snap.Window.Instance != w.Instance {
		return "", "", false, fault.Errorf(diag.DesktopWindow)
	}
	positions := make(map[string]bounds)
	var text strings.Builder
	var ambiguous bool
	var visit func(node, int)
	visit = func(n node, depth int) {
		text.WriteString(strings.Repeat(" ", min(depth, 16)))
		if strings.HasPrefix(n.Ref, "@") {
			if _, exists := positions[n.Ref]; exists {
				ambiguous = true
				return
			}
			positions[n.Ref] = n.Bounds
			text.WriteString(n.Ref)
			text.WriteByte(' ')
		}
		text.WriteString(n.Role)
		if n.Name != "" {
			text.WriteByte(' ')
			text.WriteString(strconv.Quote(s.redact(n.Name)))
		}
		if n.Value != "" && n.Value != n.Name {
			text.WriteByte(' ')
			text.WriteString(strconv.Quote(s.redact(n.Value)))
		}
		if len(n.States) > 0 {
			text.WriteString(" [" + strings.Join(n.States, ",") + "]")
		}
		text.WriteByte('\n')
		for _, c := range n.Children {
			visit(c, depth+1)
		}
	}
	visit(snap.Tree, 0)
	if ambiguous {
		return "", "", false, fault.Errorf(diag.DesktopTarget)
	}
	s.positions = positions
	if !snap.Complete {
		text.WriteString("[partial snapshot]\n")
	}
	return w.ID, text.String(), false, nil
}

func (s *Session) bindWindow(ctx context.Context, w window) {
	if w.ID != s.window.ID {
		s.point = bounds{}
	}
	s.window = w
	s.positions = nil
	if s.view == nil && s.observer.Registry != nil {
		s.view = s.observer.Attach(ctx, "desktop", s.gate.Preview(s.captureView))
	}
}
