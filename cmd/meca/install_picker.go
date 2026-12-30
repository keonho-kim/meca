//go:build !server

// Purpose: Let interactive CLI users choose optional tools before any installer writes.
// Pattern: Single terminal event loop. Explicit arguments and pipes never enter this path.
// Usage: maintenance calls chooseExtensions only for a bare install.
// Related: internal/tui/view/extensions.go, internal/commands/startup/install.go.
package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"github.com/gdamore/tcell/v3"
	"golang.org/x/term"

	"github.com/keonho-kim/meca/internal/commands/extensions"
	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func chooseExtensions(ctx context.Context, home string, lang locale.Language) ([]string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("TERM") == "dumb" || os.Getenv("CI") == "true" || os.Geteuid() == 0 {
		return nil, nil
	}
	tty, err := tcell.NewStdIoTty()
	if err != nil {
		return nil, err
	}
	screen, err := tcell.NewTerminfoScreenFromTty(tty, tcell.OptNegotiation(false))
	if err != nil {
		return nil, err
	}
	if err := screen.Init(); err != nil {
		return nil, err
	}
	defer screen.Fini()
	status := extensions.Inventory(filepath.Join(home, statefs.DirectoryName))
	var selected []string
	cursor := 0
	events := screen.EventQ()
	for {
		view.InstallChoices(screen, lang, status, extensions.Resolve(selected), cursor)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case event, ok := <-events:
			if !ok {
				return nil, context.Canceled
			}
			key, ok := event.(*tcell.EventKey)
			if !ok || !key.Pressed() {
				continue
			}
			key = input.NormalizeKey(key)
			switch key.Key() {
			case tcell.KeyEscape, tcell.KeyCtrlC:
				return nil, context.Canceled
			case tcell.KeyUp:
				cursor = (cursor + len(status.Items) - 1) % len(status.Items)
			case tcell.KeyDown:
				cursor = (cursor + 1) % len(status.Items)
			case tcell.KeyRune:
				if key.Str() == " " {
					id := status.Items[cursor].ID
					if i := slices.Index(selected, id); i >= 0 {
						selected = slices.Delete(selected, i, i+1)
					} else if !slices.Contains(extensions.Resolve(selected), id) {
						selected = append(selected, id)
					}
				}
			case tcell.KeyEnter:
				return extensions.Resolve(selected), nil
			}
		}
	}
}
