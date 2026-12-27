//go:build !server

// Purpose: Compose project-scoped startup selection and open only the chosen conversation.
// Pattern: Composition Root.
// Usage: start calls selectConversation before wiring a session's tools and model.
// Related: cmd/meca/main.go, internal/tui/startup/resume.go, internal/storage/sqlite/catalog.go.
package main

import (
	"context"
	"errors"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	tuistartup "github.com/keonho-kim/meca/internal/tui/startup"
)

func selectConversation(ctx context.Context, screen tcell.Screen, sessions *sqlite.Sessions, mode startup.Mode, language config.Language) (*sqlite.Store, bool, error) {
	if mode.Session != "" {
		store, err := sessions.Open(ctx, mode.Project, mode.Session)
		return store, err == nil, err
	}
	var filter sqlite.TitleSearch
	scope := func(ctx context.Context, all bool) (tuistartup.Conversations, error) {
		project := mode.Project
		if all {
			project = ""
		}
		snapshot, err := sessions.Conversations(ctx, project)
		if err != nil {
			return nil, err
		}
		filter = sqlite.TitleSearch{Items: snapshot}
		return tuistartup.Pages(snapshot), nil
	}
	load, err := scope(ctx, false)
	if err != nil {
		return nil, false, err
	}
	actions := tuistartup.Catalog{Branch: sessions.Branch, Scope: scope, Find: filter.Find, Save: func(ctx context.Context, row sessionstate.Conversation) error {
		if err := sessions.SaveTitle(ctx, row); err != nil {
			return err
		}
		filter.Replace(row)
		return nil
	}}
	selected, ok, err := tuistartup.Select(ctx, screen, load, sessionstate.Session{ProjectRoot: mode.Project, DisplayRoot: mode.Display}, language, actions)
	if err != nil || !ok {
		return nil, false, err
	}
	if selected.ID == "" {
		store, err := sessions.Create(ctx, selected.ProjectRoot, selected.DisplayRoot)
		return store, err == nil, err
	}
	store, err := sessions.Open(ctx, selected.ProjectRoot, selected.ID)
	if err != nil {
		return nil, false, err
	}
	if store.Session() != selected {
		return nil, false, errors.Join(faults.Errorf(diagcatalog.MecaSelectedSessionMetadataChangedSelectItAgain), store.Close())
	}
	return store, true, nil
}
