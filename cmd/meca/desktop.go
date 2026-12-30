//go:build desktop && !server && !tui

// Purpose: Run Wails on the main thread and join the complete runtime on native exit.
// Pattern: Desktop composition root.
// Usage: Build cmd/meca with the desktop and production tags.
// Related: internal/desktop/shell/app.go, cmd/meca/server.go.
package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/desktop/shell"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

const desktopBuild = true

func startDesktop(ctx context.Context, mode startup.Mode, home string, started time.Time) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := shell.New(filepath.Join(home, statefs.DirectoryName))
	type endpoint struct {
		link   func(bool) string
		active func() int
	}
	ready := make(chan endpoint, 1)
	host := &desktopHost{
		languageChanged: s.ChangeLanguage,
		monitor:         s.Monitor, access: s, pick: s.PickFolder, offer: s.ClaimExtensionOffer,
		ready: func(link func(bool) string, active func() int) { ready <- endpoint{link, active} },
		finished: func(t receipt.Task) {
			s.Finished(t.Outcome == string(work.Completed) && t.Persistence == receipt.PersistenceConfirmed)
		},
	}
	done := make(chan error, 1)
	go func() {
		defer cancel()
		done <- fault.Guard(func() error {
			return withRuntime(ctx, mode, home, started, func(ctx context.Context, m startup.Mode, cfg config.Config, home string, vault *credentials.Vault, sessions *sqlite.Sessions, web *browser.Engine) error {
				s.ChangeLanguage(ctx, cfg.Language)
				return serve(ctx, m, cfg, home, vault, sessions, web, host)
			})
		})
	}()
	// Cocoa can terminate immediately after its shutdown callback, without
	// returning from Run. Wait for server drain and session closure there too.
	join := sync.OnceValue(func() error { cancel(); return <-done })
	defer join()
	select {
	case ep := <-ready:
		err := s.Run(ctx, ep.link, ep.active, func() { join() })
		return errors.Join(err, join())
	case <-ctx.Done():
		return join()
	}
}
