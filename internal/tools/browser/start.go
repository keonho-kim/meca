// Purpose: Prepare isolated directories and launch options for a browser session.
// Pattern: Lazy session initialization with cleanup on failure.
// Usage: Called while Session.Run owns the session gate.
// Related: internal/tools/browser/session.go, internal/tools/browser/chromium/isolation.go.
package browser

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/browser/chromium"
)

func (s *Session) start(ctx context.Context) (err error) {
	if s.work != "" {
		return nil
	}
	// Register before provisioning so shutdown cannot miss a starting helper.
	if !s.engine.used(s) {
		return fault.Errorf(diag.BrowserClosed)
	}
	defer func() {
		if err != nil && s.work == "" {
			s.engine.forget(s)
		}
	}()
	if err := s.engine.evictIdleRenderer(); err != nil {
		return err
	}
	release, err := s.engine.acquire(ctx, false)
	if err != nil {
		return err
	}
	started := false
	defer func() {
		if !started {
			release()
		}
	}()
	paths, err := s.prepare(ctx, s.state)
	if err != nil {
		return err
	}
	defer func() {
		if !started {
			err = errors.Join(err, paths.Close())
		}
	}()
	if err = s.initFiles(); err != nil {
		return err
	}
	s.paths = paths
	s.helperStarted = false
	s.stopped = false
	s.releaseBrowser = release
	started = true
	if err = s.join(ctx); err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		return errors.Join(err, s.closeLocked(cleanup))
	}
	return nil
}

// ready is a read-only handshake. Only then may the caller send the
// first requested URL. Never replay navigation after an ambiguous result.
func (s *Session) ready(ctx context.Context) error {
	address, err := s.url(ctx)
	if err != nil {
		return err
	}
	if address != "about:blank" {
		return fault.Errorf(diag.BrowserProbePage)
	}
	return nil
}

func (s *Session) initFiles() error {
	work, err := os.MkdirTemp(s.base, "browser-")
	if err != nil {
		return err
	}
	// Unix socket names must stay short even when macOS TMPDIR has a long prefix.
	socketDir := "/tmp"
	if runtime.GOOS == "windows" {
		socketDir = ""
	}
	sockets, err := os.MkdirTemp(socketDir, "meca-b-")
	if err != nil {
		os.RemoveAll(work)
		return err
	}
	config := filepath.Join(work, "config.json")
	if err := os.WriteFile(config, []byte(`{"json":true,"colorScheme":"light","screenshotFormat":"png","args":"`+strings.Join(chromium.IsolationArgs(), ",")+`"}`), 0600); err != nil {
		os.RemoveAll(work)
		os.RemoveAll(sockets)
		return err
	}
	s.work, s.sockets, s.config, s.name = work, sockets, config, "meca-"+rand.Text()
	return nil
}
