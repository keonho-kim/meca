//go:build !server

// Purpose: Compose local conversation modes and terminal session transitions.
// Pattern: Build-selected composition root.
// Usage: start dispatches validated startup modes here.
// Related: cmd/meca/main.go, cmd/meca/conversation.go, cmd/meca/selection.go.
package main

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/gdamore/tcell/v3"
	"golang.org/x/term"

	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/workspace"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tui/clipboard"
	tuisession "github.com/keonho-kim/meca/internal/tui/session"
)

func runClipboardWorker(args []string) (bool, int) { return clipboard.RunWorker(args) }

func runMode(ctx context.Context, mode startup.Mode, configuration config.Config, home string, vault *credentials.Vault, sessions *sqlite.Sessions, web *browser.Engine) (err error) {
	if mode.Print {
		return runHeadless(ctx, mode, configuration, home, vault, sessions, web)
	}
	if mode.Server {
		return runServer(ctx, mode, configuration, home, vault, sessions, web)
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return faults.Errorf(diagcatalog.MecaNoninteractiveOutputRequired)
	}
	started := time.Now()
	// Without terminal identification avoid waiting for unanswered probes.
	// TCELL_NEGOTIATE=auto or disable is applied by tcell after these defaults.
	screen, err := tcell.NewScreen(tcell.OptNegotiation(os.Getenv("TERM_PROGRAM") != "" || os.Getenv("COLORTERM") != ""))
	if err != nil {
		return err
	}
	if err = screen.Init(); err != nil {
		return err
	}
	defer screen.Fini()
	diagnostics.Phase(ctx, "terminal_init", started)
	store, selected, err := selectConversation(ctx, screen, sessions, mode, configuration.Language)
	if err != nil || !selected {
		return err
	}
	project := workspace.New(store.Session().ProjectRoot, home, vault.State, vault, web, nil)
	defer func() { err = errors.Join(err, project.Close()) }()
	for {
		session := store.Session()
		action, runErr := runConversation(ctx, screen, configuration, project, sessions, store, mode.Execution)
		if runErr != nil {
			return runErr
		}
		if action != tuisession.NewSession || ctx.Err() != nil {
			return nil
		}
		mode.Execution = nil
		configuration, err = config.Load(vault.State)
		if err != nil {
			return err
		}
		store, err = sessions.Create(ctx, session.ProjectRoot, session.DisplayRoot)
		if err != nil {
			return err
		}
	}
}
