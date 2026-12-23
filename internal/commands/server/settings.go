// Purpose: Commit default and conversation model changes.
// Pattern: Reserved state transition around existing configuration and model I/O use cases.
// Usage: Model operations keep network and credential persistence outside the state mutex.
// Related: internal/commands/modelchange/commit.go, internal/commands/server/operations.go, internal/commands/server/execution_settings.go.
package server

import (
	"context"

	conversationruntime "github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/modelchange"
	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

func (s *Service) SetModel(ctx context.Context, value ModelSettings) (Snapshot, error) {
	if value.DefaultModel {
		if value.Session != "" || value.Remember {
			return Snapshot{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerChangeExactlyOneSettingPerCommand)
		}
		return s.setDefaultModel(ctx, value)
	}
	change, err := s.beginTargetChange(ctx, value.Session)
	if err != nil {
		return Snapshot{}, err
	}
	defer change.finish()
	if change.conversation == nil {
		return Snapshot{}, faults.New(diagcatalog.FailedPrecondition, diagcatalog.ServerOpenASessionFirst)
	}
	if err := s.sessionIdle(change.conversation); err != nil {
		return Snapshot{}, err
	}
	err = s.selectModel(change, value)
	return s.targetState(change.conversation), err
}

// selectModel requires a change reservation. Commit owns partial-default failure semantics.
func (s *Service) selectModel(change sessionChange, value ModelSettings) error {
	c := change.conversation
	if c.Models == nil || c.Runtime.Vault == nil {
		return faults.New(diagcatalog.FailedPrecondition, diagcatalog.ServerSessionModelPersistenceIsUnavailable)
	}
	credential, err := modelchange.ParseCredential(value.Credential)
	if err != nil {
		return err
	}
	value.Credential = credential
	if err := c.Runtime.Vault.Remember(value.Credential); err != nil {
		return err
	}
	previousSelection, err := c.modelSelection(change.config.Model)
	if err != nil {
		return err
	}
	prepared, err := s.prepareModelChange(change.ctx, change.config, value, previousSelection)
	if err != nil {
		return err
	}
	adopted := false
	defer func() {
		if !adopted && prepared.Close != nil {
			prepared.Close()
		}
	}()
	if err := change.ctx.Err(); err != nil {
		return err
	}
	var remember func(connection.Selection) error
	next := change.config
	if value.Remember {
		remember = func(selection connection.Selection) error {
			var err error
			next, err = s.options.UpdateConfig(change.ctx, func(latest *config.Config) {
				latest.Model = config.RememberModel(selection)
			})
			return err
		}
	}
	committed, err := modelchange.Commit(change.ctx, c.Models, c.Runtime.Vault, c.Runtime.Session.ID, prepared.Selection, value.Credential, remember)
	if err != nil {
		if committed.Uncertain {
			s.mu.Lock()
			previous := c.Model
			c.Model, c.Runtime.Selection = nil, connection.Selection{}
			c.InheritsModel = false
			s.publish(Event{Session: c.Runtime.Session.ID, Record: eventKind("model_unavailable")})
			s.mu.Unlock()
			previous.Close()
		}
		return err
	}
	s.mu.Lock()
	c.InheritsModel = false
	if value.Remember && committed.DefaultError == nil {
		s.options.Config = next
		s.publish(Event{Record: eventKind("settings_changed")})
	}
	previous := s.installModel(c, prepared, committed.Selection)
	s.mu.Unlock()
	adopted = true
	previous.Close()
	return committed.DefaultError
}

func (value ModelSettings) selection() (connection.Selection, error) {
	if value.External != nil {
		if err := value.External.Check(); err != nil {
			return connection.Selection{}, err
		}
		if value.Provider != "" || value.Endpoint != "" || value.Credential != "" {
			return connection.Selection{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.HostInvalid, "mixed model settings")
		}
		return connection.Selection{External: value.External, Connection: value.External.Connection(), Model: value.Name, Thinking: value.Thinking, ReasoningEffort: value.Effort}, nil
	}
	return (config.SavedModel{External: value.External, Provider: connection.ProviderKind(value.Provider), Endpoint: value.Endpoint, Name: value.Name, Thinking: value.Thinking, ReasoningEffort: value.Effort}).Selection()
}

func (s *Service) prepareModelChange(ctx context.Context, cfg config.Config, value ModelSettings, previous connection.Selection) (PreparedModel, error) {
	if value.External != nil && value.Credential != "" {
		return PreparedModel{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.HostInvalid, "external credential")
	}
	selected, err := value.selection()
	if err != nil {
		return PreparedModel{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.WrappedCause, err)
	}
	if value.Credential == "" && previous.Connection.ID == selected.Connection.ID {
		selected.Connection.CredentialRef = previous.Connection.CredentialRef
	}
	return s.options.PrepareModel(ctx, selected, value.Credential, modelDefaults(cfg))
}

func modelDefaults(cfg config.Config) setup.Defaults {
	return setup.Defaults{ContextLength: cfg.ContextLength, Thinking: cfg.Thinking}
}

// installModel transfers a prepared client while the caller holds s.mu.
func (s *Service) installModel(c *Conversation, prepared PreparedModel, selected connection.Selection) *conversationruntime.Model {
	previous := c.Model
	c.Runtime.Selection, c.Model = selected, conversationruntime.NewModel(prepared.Generator, prepared.Close)
	s.publish(Event{Session: c.Runtime.Session.ID, Record: eventKind("model_changed")})
	return previous
}
