// Purpose: Own model-setting drafts, capability selections and prepared-client cleanup.
// Pattern: Event-loop-owned settings component.
// Usage: Session lifecycle and input handlers use Form until save or discard.
// Related: internal/tui/settings/model/controls.go, internal/tui/settings/model/display.go, internal/tui/session/model_form_setup.go.
package model

import (
	"strings"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	"github.com/keonho-kim/meca/internal/tui/input"
)

const (
	Provider = iota
	Endpoint
	Credential
	Routing
	Name
	Thinking
	Effort
	Destination
	Information
	Diagnostic
	RowCount
)

type Form struct {
	Provider, Row, route                                  int
	Endpoint, Credential, Name                            input.Editor
	Editing, Confirm, Global, KeyChanged, ControlsChanged bool
	Saving                                                bool
	Thinking                                              *bool
	Effort                                                string
	credentialRef, credentialOwner                        string
	Prepared                                              *connection.Selection
	Client                                                *httpclient.Client
	Models                                                []string
	Candidates                                            map[string]Candidate
	Hints                                                 []string
	Hint                                                  int
	Details                                               bool
	DetailsOffset                                         int
	Revision                                              int
	ConnectionRevision                                    int
	Catalog                                               bool
}

func New(selected connection.Selection) *Form {
	f := &Form{Global: true}
	providers := connection.Providers()
	for i, provider := range providers {
		if provider.Kind == selected.Connection.Kind {
			f.Provider = i
			break
		}
	}
	f.Endpoint.Set(providers[f.Provider].Endpoint)
	if selected.Model != "" {
		f.Endpoint.Set(selected.Connection.Endpoint)
		f.Name.Set(selected.Model)
		f.ReadRoute()
		f.credentialRef, f.credentialOwner = selected.Connection.CredentialRef, selected.Connection.ID
		f.Prepared = &selected
		f.Thinking, f.Effort = selected.Thinking, selected.Effort()
		f.ApplyDefaults()
	}
	return f
}

func (f *Form) Close(active *httpclient.Client) {
	if f.Client != nil && f.Client != active {
		f.Client.Close()
	}
	f.Client = nil
	f.Credential.Set("")
}

func (f *Form) Editor() *input.Editor {
	switch f.Row {
	case Endpoint:
		return &f.Endpoint
	case Credential:
		return &f.Credential
	case Name:
		return &f.Name
	default:
		return nil
	}
}

func (f *Form) Connection() (connection.Connection, error) {
	if strings.TrimSpace(f.Endpoint.String()) == "" {
		return connection.Connection{}, faults.Errorf(diagcatalog.ModelEndpointCannotBeEmpty)
	}
	c, err := connection.New(connection.Providers()[f.Provider].Kind, f.Endpoint.String())
	if err == nil && c.ID == f.credentialOwner && !f.KeyChanged {
		c.CredentialRef = f.credentialRef
	}
	return c, err
}

func (f *Form) Selection() connection.Selection {
	c, _ := f.Connection()
	next := connection.Selection{Connection: c, Model: f.ModelID()}
	if f.Prepared != nil && f.Prepared.Connection.ID == c.ID && f.Prepared.Model == next.Model {
		next = *f.Prepared
		next.Connection = c
	}
	next.Thinking, next.ReasoningEffort = f.Thinking, nil
	if f.Effort != "" {
		value := f.Effort
		next.ReasoningEffort = &value
	}
	return next
}

func (f *Form) Options() connection.Reasoning {
	kind := connection.Providers()[f.Provider].Kind
	if f.Prepared != nil {
		return connection.ReasoningOptions(kind, f.Prepared.Details)
	}
	return connection.ReasoningOptions(kind, &connection.ModelInfo{ID: f.ModelID()})
}

func (f *Form) ApplyDefaults() {
	options := f.Options()
	if f.Thinking == nil {
		f.Thinking = options.KnownDefault()
	}
	if f.Effort == "" {
		f.Effort = options.Default
	}
}

func (f *Form) Invalidate(connectionChanged bool) {
	f.Revision++
	f.DetailsOffset = 0
	if f.Client != nil {
		f.Client.Close()
		f.Client = nil
	}
	f.Prepared, f.Thinking, f.Effort, f.ControlsChanged = nil, nil, "", false
	if connectionChanged {
		f.ConnectionRevision++
		f.Models, f.Hints, f.Candidates = nil, nil, nil
	}
}
func (f *Form) RefreshHints() {
	if f.Editing && f.Row == Name {
		id := f.Name.String()
		f.Hints = f.suggestions(id)
		f.Hint = 0
		for i, hint := range f.Hints {
			if strings.EqualFold(hint, id) {
				f.Hint = i
				break
			}
		}
	}
}

// AcceptHint applies the highlighted serving ID before leaving the editor.
func (f *Form) AcceptHint() {
	if !f.Editing || f.Row != Name || len(f.Hints) == 0 {
		return
	}
	if id := f.Hints[f.Hint]; id != f.Name.String() {
		f.Name.Set(id)
		f.Invalidate(false)
	}
	f.Editing, f.Hints = false, nil
}

var routes = [...]string{"", connection.Nitro, connection.Floor}

func (f *Form) openRouter() bool {
	return connection.Providers()[f.Provider].Kind == connection.OpenRouter
}

// ReadRoute separates a saved or pasted routing shortcut from the editable catalog ID.
func (f *Form) ReadRoute() {
	if !f.openRouter() {
		return
	}
	base, suffix := connection.SplitOpenRouterModel(strings.TrimSpace(f.Name.String()))
	if suffix != "" {
		f.Name.Set(base)
		for i, s := range routes {
			if suffix == s {
				f.route = i
			}
		}
	}
}

func (f *Form) ModelID() string {
	id := strings.TrimSpace(f.Name.String())
	if id == "" || !f.openRouter() {
		return id
	}
	if _, suffix := connection.SplitOpenRouterModel(id); suffix != "" {
		return id
	}
	return id + routes[f.route]
}

func (f *Form) Move(delta int) {
	f.Details = false
	if f.Row == Name {
		f.ReadRoute()
	}
	f.Row = (f.Row + delta + RowCount) % RowCount
	if f.Row == Routing && !f.openRouter() {
		f.Row += delta
	}
	f.Editing, f.Hints = false, nil
}
