// Purpose: Prepare private configuration, real prompts and session storage for executable tests.
// Pattern: Per-test filesystem fixture with opt-in bundled skills.
// Usage: Team, conversation, external host and browser tests supply a fresh temporary home.
// Related: internal/config/bootstrap/bootstrap.go, internal/config/prompts/prompts.go, internal/storage/sqlite/catalog.go.
package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/bootstrap"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/prompts"
	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/runtime/workspace"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func runtimeFixture(t *testing.T, home string, bundledSkills bool) (config.Config, string, *sqlite.Sessions) {
	t.Helper()
	state := filepath.Join(home, statefs.DirectoryName)
	cfg := config.Defaults()
	if bundledSkills {
		var err error
		cfg, err = bootstrap.Initialize(t.Context(), home)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		if err := config.Save(state, cfg); err != nil {
			t.Fatal(err)
		}
		root, err := statefs.Open(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(prompts.Bootstrap(root), root.Close()); err != nil {
			t.Fatal(err)
		}
	}
	sessions, err := sqlite.OpenSessions(filepath.Join(state, "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg, state, sessions
}

func testWorkspace(t testing.TB, home, state, project string, vault *credentials.Vault) *workspace.Workspace {
	t.Helper()
	w := workspace.New(project, home, state, vault, nil, nil)
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	return w
}

// Team and Swarm exercise the same workspace, private journal and credential owner.
func testCollaboration(t *testing.T, ctx context.Context, home, state string, catalog *sqlite.Sessions, project string) (*sqlite.Store, *workspace.Workspace, *teamrequest.Service) {
	t.Helper()
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	scope := testWorkspace(t, home, state, store.Session().ProjectRoot, &credentials.Vault{State: state})
	return store, scope, scope.Team(store, nil)
}

func seedPair(t *testing.T, store *sqlite.Store) []string {
	t.Helper()
	names := make([]string, 2)
	for i := range names {
		member, err := store.CreateTeamAgent(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		names[i] = member.ID
	}
	return names
}
