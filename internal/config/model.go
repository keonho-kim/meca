// Purpose: Describe remembered direct/external models and their model-bound controls.
// Pattern: Configuration value boundary.
// Usage: Setup remembers non-secret connection fields; startup rebuilds an unverified selection.
// Related: internal/config/settings.go, internal/tui/session/session.go, internal/commands/modelchange/commit.go.
package config

import (
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type SavedModel struct {
	External        *connection.ExternalRef `toml:"external,omitempty"`
	Thinking        *bool                   `toml:"thinking,omitempty"`
	ReasoningEffort *string                 `toml:"reasoning_effort,omitempty"`
	Provider        connection.ProviderKind `toml:"provider"`
	Endpoint        string                  `toml:"endpoint"`
	Name            string                  `toml:"name"`
	CredentialRef   string                  `toml:"credential_ref,omitempty"`
}

// Resolve keeps the conversation choice authoritative. An absent default
// is valid and explicit connections survive removal of their provider.
func (m *SavedModel) Resolve(selected connection.Selection) (connection.Selection, error) {
	if m == nil || !selected.InheritsDefault() {
		return selected, nil
	}
	return m.Selection()
}

func RememberModel(selected connection.Selection) *SavedModel {
	return &SavedModel{External: selected.External, Provider: selected.Connection.Kind, Endpoint: selected.Connection.Endpoint, Name: selected.Model, CredentialRef: selected.Connection.CredentialRef, Thinking: selected.Thinking, ReasoningEffort: selected.ReasoningEffort}
}

func (m SavedModel) Selection() (connection.Selection, error) {
	if m.External != nil {
		if !connection.ValidExternalID(m.Name) {
			return connection.Selection{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.HostInvalid, "saved model identity")
		}
		if m.Provider != "" || m.Endpoint != "" || m.CredentialRef != "" {
			return connection.Selection{}, faults.New(diagcatalog.InvalidArgument, diagcatalog.HostInvalid, "mixed model settings")
		}
		if err := m.checkReasoning(); err != nil {
			return connection.Selection{}, err
		}
		if err := m.External.Check(); err != nil {
			return connection.Selection{}, err
		}
		return connection.Selection{External: m.External, Connection: m.External.Connection(), Model: m.Name, Thinking: m.Thinking, ReasoningEffort: m.ReasoningEffort}, nil
	}
	conn, err := connection.New(m.Provider, m.Endpoint)
	if err != nil {
		return connection.Selection{}, err
	}
	if strings.TrimSpace(m.Name) == "" || len(m.Name) > 512 || strings.ContainsAny(m.Name, "\r\n\x00") || len(m.CredentialRef) > 128 || strings.ContainsAny(m.CredentialRef, "\r\n\x00") {
		return connection.Selection{}, faults.Errorf(diagcatalog.ConfigInvalidSavedModelNameOrCredentialReference)
	}
	conn.CredentialRef = m.CredentialRef
	if err := m.checkReasoning(); err != nil {
		return connection.Selection{}, err
	}

	return connection.Selection{Connection: conn, Model: m.Name, Thinking: m.Thinking, ReasoningEffort: m.ReasoningEffort}, nil
}

func (m SavedModel) checkReasoning() error {
	if m.ReasoningEffort == nil {
		return nil
	}
	if err := connection.CheckEffortName(*m.ReasoningEffort); err != nil {
		return err
	}
	if *m.ReasoningEffort != "" && m.Thinking == nil {
		return faults.Errorf(diagcatalog.ConfigSavedEffortRequiresAThinkingSetting)
	}
	return nil
}
