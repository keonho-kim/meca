// Purpose: Verify settings after committed, partial or uncertain writes.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/commands/server.
// Related: internal/commands/server/service.go, internal/config/settings.go, internal/commands/server/settings.go.
package server

import (
	"context"
	"errors"
	"github.com/keonho-kim/meca/internal/agent/work"
	"sync/atomic"
	"testing"

	"github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func TestRememberedModelSurvivesLanguageChanges(t *testing.T) {
	s := detailFixture(&detailHistory{}, &credentials.Vault{})
	defer s.Close()
	conn, err := connection.New(connection.Ollama, "")
	if err != nil {
		t.Fatal(err)
	}
	selected := connection.Selection{Connection: conn, Model: "first"}
	s.options.PrepareModel = func(context.Context, connection.Selection, string, setup.Defaults) (PreparedModel, error) {
		return PreparedModel{Selection: selected}, nil
	}
	var saved config.Config
	fail := false
	s.options.UpdateConfig = func(_ context.Context, apply func(*config.Config)) (config.Config, error) {
		next := s.options.Config
		apply(&next)
		if fail {
			return config.Config{}, errors.New("disk unavailable")
		}
		saved = next
		return next, nil
	}
	if _, err := s.SetModel(t.Context(), ModelSettings{Session: s.State().Session.ID, Provider: "ollama", Name: "fixture", Remember: true}); err != nil {
		t.Fatal(err)
	}
	language := "ko"
	if _, err := s.SetLanguage(t.Context(), language); err != nil {
		t.Fatal(err)
	}
	if saved.Model == nil || saved.Model.Name != "first" {
		t.Fatal("language change discarded remembered model", saved.Model)
	}
	fail = true
	selected.Model = "second"
	if _, err := s.SetModel(t.Context(), ModelSettings{Session: s.State().Session.ID, Provider: "ollama", Name: "fixture", Remember: true}); err == nil {
		t.Fatal("default failure was hidden")
	}
	if s.State().Selection.Model != "second" {
		t.Fatal("committed session model was discarded")
	}
	fail = false
	language = "en"
	if _, err := s.SetLanguage(t.Context(), language); err != nil {
		t.Fatal(err)
	}
	if saved.Model.Name != "first" {
		t.Fatal("failed default save silently changed global selection", saved.Model)
	}
}

type unreadableSelection struct{}

func (unreadableSelection) SaveSelection(context.Context, string, connection.Selection) error {
	return errors.New("commit acknowledgement lost")
}

func (unreadableSelection) Selection(context.Context, string) (connection.Selection, error) {
	return connection.Selection{}, errors.New("database unavailable")
}

func TestUncertainModelSaveInvalidatesLiveConnection(t *testing.T) {
	s := detailFixture(&detailHistory{}, &credentials.Vault{})
	defer s.Close()
	var previousClosed, candidateClosed atomic.Int32
	s.conversations.conversation.Model = conversation.NewModel(nil, func() { previousClosed.Add(1) })
	s.conversations.conversation.Runtime.Selection = connection.Selection{Model: "old"}
	s.conversations.conversation.Models = unreadableSelection{}
	s.options.PrepareModel = func(context.Context, connection.Selection, string, setup.Defaults) (PreparedModel, error) {
		return PreparedModel{Selection: connection.Selection{Model: "new"}, Close: func() { candidateClosed.Add(1) }}, nil
	}
	state, err := s.SetModel(t.Context(), ModelSettings{Session: s.State().Session.ID, Provider: "ollama", Name: "new"})
	if err == nil || state.Selection.Model != "" || s.conversations.conversation.Model != nil {
		t.Fatalf("uncertain write left an active model: %+v %v", state.Selection, err)
	}
	if previousClosed.Load() != 1 || candidateClosed.Load() != 1 {
		t.Fatal("connection owner not released", previousClosed.Load(), candidateClosed.Load())
	}
}

func TestSwarmSettingsPartialSave(t *testing.T) {
	s := detailFixture(&detailHistory{}, &credentials.Vault{})
	defer s.Close()
	c := s.conversations.conversation
	c.Team = &teamrequest.Service{Spawn: func(context.Context, work.Task) (teamrequest.Worker, error) {
		panic("unexpected execution")
	}}
	s.options.Config = config.Defaults()
	if state, err := s.Configure(t.Context(), c.Runtime.Session.ID, ExecutionSettings{Team: new(true)}); err != nil || !state.Team || state.Swarm {
		t.Fatal(state.Team, state.Swarm, err)
	}
	failure := errors.New("write failed")
	s.options.UpdateConfig = func(context.Context, func(*config.Config)) (config.Config, error) { return config.Config{}, failure }
	patch := ExecutionSettings{Swarm: new(true), SwarmConcurrency: new(int32(16))}
	if _, err := s.Configure(t.Context(), c.Runtime.Session.ID, patch); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if state := s.State(); !state.Swarm || state.Team || state.SwarmConcurrency != config.DefaultSwarmConcurrency {
		t.Fatal("reported preferences do not match committed values")
	}
	s.options.UpdateConfig = func(_ context.Context, apply func(*config.Config)) (config.Config, error) {
		cfg := s.options.Config
		apply(&cfg)
		return cfg, nil
	}
	if state, err := s.Configure(t.Context(), c.Runtime.Session.ID, patch); err != nil || !state.Swarm || state.SwarmConcurrency != 16 {
		t.Fatal(state.SwarmConcurrency, err)
	}

	if _, err := s.Configure(t.Context(), c.Runtime.Session.ID, ExecutionSettings{Team: new(true), Swarm: new(true)}); err == nil {
		t.Fatal("accepted conflicting modes")
	}
	if state, err := s.Configure(t.Context(), c.Runtime.Session.ID, ExecutionSettings{Swarm: new(false)}); err != nil || state.Team || state.Swarm {
		t.Fatal("expected Single after Swarm", err)
	}
}
