// Purpose: Own one isolated browser lifetime and serialize observations with its actions.
// Pattern: Lazy session adapter with cancellable admission and explicit shutdown.
// Usage: Each local executor owns one Session; request completion and executor close call Close.
// Related: internal/tools/browser/capture.go, internal/tools/browser/results.go.
package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
	"github.com/keonho-kim/meca/internal/tools/browser/telemetry"
	"github.com/keonho-kim/meca/internal/tools/browser/webfetch"
)

type Session struct {
	member                                   membership
	env                                      []string
	observer                                 surface.Observer
	view                                     *surface.Source
	pointer                                  surface.Frame
	preview                                  *localPreview
	recent                                   documentView
	pending                                  string
	engine                                   *Engine
	gate                                     chan struct{}
	mu                                       sync.Mutex
	address                                  string
	state, base, work, sockets, config, name string
	paths                                    runtime.Paths
	redact                                   func(string) string
	version                                  func() int
	prepare                                  func(context.Context, string) (runtime.Paths, error)
	results                                  []storedResult
	documents                                *webfetch.Documents
	snapshot                                 snapshotBaseline
	releaseBrowser                           func()
	helperStarted, stopped                   bool
}

func New(state, base string, redact func(string) string, version func() int, engine *Engine) *Session {
	var access *webfetch.Client
	if engine != nil {
		access = engine.client
	}
	return &Session{engine: engine, gate: make(chan struct{}, 1), state: state, base: base, redact: redact, version: version, prepare: runtime.OpenInstalled,
		documents: webfetch.NewDocuments(access, base, redact, version)}
}

// AvailableTools reports the installed capabilities without opening a browser.
func (s *Session) AvailableTools() (interactive, fetch bool) {
	interactive = runtime.Available(s.state)
	return interactive, s.documents != nil && (interactive || runtime.ChromeAvailable(s.state))
}

func (s *Session) Current() string         { s.mu.Lock(); defer s.mu.Unlock(); return s.address }
func (s *Session) setAddress(value string) { s.mu.Lock(); s.address = value; s.mu.Unlock() }

func (s *Session) Run(ctx context.Context, r Request, expectedURL string) (out Page, err error) {
	if err := r.Validate(); err != nil {
		return out, err
	}
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return out, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	defer func() {
		if s.work != "" && !s.stopped {
			s.engine.used(s)
			if err == nil && telemetry.Enabled(ctx) {
				owner := s
				if s.member.owner != nil {
					owner = s.member.owner.host
				}
				if data, readErr := os.ReadFile(filepath.Join(owner.sockets, owner.name+".pid")); readErr == nil {
					if pid, parseErr := strconv.Atoi(strings.TrimSpace(string(data))); parseErr == nil {
						telemetry.Observe(ctx, pid, "interactive")
					}
				}
			}
		}
	}()
	fresh := s.work == ""
	defer func() {
		if (ctx.Err() != nil || (fresh || r.Path != "") && err != nil) && s.work != "" {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
			defer cancel()
			err = errors.Join(err, s.closeLocked(cleanup))
		}
	}()
	if r.Limit == 0 && (r.Cursor != "" || r.View != "" && r.View != "screenshot") {
		r.Limit = toolapi.TextPage(ctx, maxCapture, len(expectedURL))
		if r.Limit < utf8.UTFMax {
			return out, fault.New(diag.ResourceExhausted, diag.BrowserLimit)
		}
	}
	if r.Cursor != "" {
		return s.page(r)
	}
	if r.Action == "close" {
		return out, s.closeLocked(ctx)
	}
	if s.work == "" {
		if r.Interaction() && s.pending != expectedURL {
			return out, fault.Errorf(diag.BrowserStale)
		}
		if page, ok, err := s.reuseDocument(ctx, r); ok || err != nil {
			return page, err
		}
	}
	if r.Action != "open" && (s.work == "" || s.stopped) {
		return out, fault.Errorf(diag.BrowserClosed)
	}
	if s.stopped {
		if err := s.closeLocked(ctx); err != nil {
			return out, err
		}
	}
	if err := s.start(ctx); err != nil {
		return out, err
	}
	if s.member.owner != nil {
		if err := s.member.owner.refresh(ctx); err != nil {
			return out, err
		}
	}
	if s.view == nil && s.observer.Registry != nil {
		s.view = s.observer.Attach(ctx, "browser", s.captureView)
	}
	if r.Path != "" {
		r.URL, err = s.previewURL(r.Project, r.Path)
		if err != nil {
			return out, err
		}
	} else if r.Action == "open" && s.preview != nil && !strings.HasPrefix(r.URL, s.preview.prefix) {
		s.stopPreview()
	}
	if r.View != "" {
		return s.inspect(ctx, r)
	}
	if r.Interaction() {
		address, err := s.url(ctx)
		if err != nil {
			return out, err
		}
		if address != expectedURL {
			return out, fault.Errorf(diag.BrowserStale)
		}
	}
	// An open of the current live location should not reset forms or scroll.
	if r.Action == "open" && pageLocation(s.Current()) == pageLocation(s.visibleURL(r.URL)) {
		current, err := s.url(ctx)
		if err != nil {
			return out, err
		}
		if pageLocation(current) == pageLocation(s.visibleURL(r.URL)) {
			return Page{URL: s.redact(current), Text: diag.Text(diag.BrowserActionCompleted)}, nil
		}
	}
	if r.Action == "open" || r.Action == "reload" || r.Action == "back" || r.Action == "forward" {
		s.snapshot = snapshotBaseline{}
	}
	s.track(ctx, r)
	data, err := s.batchWithURL(ctx, 64<<10, r.args(), true)
	if err != nil {
		return out, err
	}

	data.Close()
	return Page{URL: s.redact(s.Current()), Text: diag.Text(diag.BrowserActionCompleted)}, nil
}
func (s *Session) url(ctx context.Context) (string, error) {
	data, err := s.invoke(ctx, "get", "url")
	if err != nil {
		return "", err
	}
	defer data.Close()
	address, err := responseURL(data.data)
	if err == nil {
		address = s.visibleURL(address)
		s.setAddress(address)
	}
	return address, err
}

func (s *Session) Close(ctx context.Context) error {
	if ctx.Err() != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		ctx = cleanup
	}
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	var documentsErr error
	if s.documents != nil {
		documentsErr = s.documents.Close()
	}
	return errors.Join(documentsErr, s.closeLocked(ctx))
}
func (s *Session) closeLocked(ctx context.Context) error {
	s.stopPreview()
	s.recent = documentView{}
	if s.pending != "" {
		s.pending = ""
		s.setAddress("")
	}
	if s.work == "" {
		return nil
	}
	if !s.stopped {
		if s.helperStarted {
			receipt, err := s.invoke(ctx, "close")
			if err != nil {
				return fault.Errorf(diag.BrowserClose, err)
			}
			receipt.Close()
		}
		s.helperStarted = false
		s.detach()
		s.stopped = true
		s.results = nil
		s.snapshot = snapshotBaseline{}
		s.setAddress("")
	}
	if err := s.member.leave(ctx); err != nil {
		return err
	}
	s.engine.forget(s)
	if s.releaseBrowser != nil {
		s.releaseBrowser()
		s.releaseBrowser = nil
	}
	err := errors.Join(s.paths.Close(), os.RemoveAll(s.work), os.RemoveAll(s.sockets))
	if err != nil {
		return err
	}
	s.work, s.sockets, s.config, s.name = "", "", "", ""
	s.paths = runtime.Paths{}
	s.env = nil
	return nil
}

func (s *Session) maskVersion() int {
	if s.version == nil {
		return 0
	}
	return s.version()
}
