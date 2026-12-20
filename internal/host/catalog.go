// Purpose: Validate immutable app catalogs and resolve stable model/tool references.
// Pattern: Registration trust boundary.
// Usage: External adapters bind only the currently registered catalog version.
// Related: internal/host/registry.go, internal/provider/connection/external.go.
package host

import (
	"encoding/json"
	"slices"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/identity"
)

func checkRegistration(v Registration, size int) error {
	if len(v.Key) > 128 || v.Key != "" && !connection.ValidExternalID(v.Key) || v.Protocol != Protocol || !connection.ValidExternalID(v.App) || !connection.ValidExternalID(v.Version) || len(v.Models) > 128 || len(v.Tools) > 128 || size > 1<<20 {
		return fault.New(diag.InvalidArgument, diag.HostInvalid, "registration")
	}
	seen := map[string]bool{}
	for _, m := range v.Models {
		if !connection.ValidExternalID(m.Ref) || !connection.ValidExternalID(m.Source) || !connection.ValidExternalID(m.Info.ID) || seen[m.Ref] {
			return fault.New(diag.InvalidArgument, diag.HostInvalid, "model descriptor")
		}
		report := identity.Report{}
		report.Add("external_host", "upstream", m.Source)
		if report.Incomplete || len(report.Facts) != 1 {
			return fault.New(diag.InvalidArgument, diag.HostInvalid, "secret-free source identity")
		}
		if err := m.Info.Check(); err != nil {
			return err
		}
		seen[m.Ref] = true
	}
	seen = map[string]bool{}
	for _, d := range v.Tools {
		if err := (tool.Call{ID: "registration", Name: d.Name, Arguments: json.RawMessage(`{}`)}).Check(); err != nil {
			return err
		}
		if d.Name == "codemode" || seen[d.Name] || d.Description == "" || d.Effect > policy.ProcessControl {
			return fault.New(diag.InvalidArgument, diag.HostInvalid, "tool definition")
		}
		if err := checkParameters(d.Parameters, 0); err != nil {
			return err
		}
		seen[d.Name] = true
	}
	return nil
}
func checkParameters(fields []tool.Parameter, depth int) error {
	if depth > 4 || len(fields) > 64 {
		return fault.New(diag.InvalidArgument, diag.HostInvalid, "parameter depth")
	}
	seen := map[string]bool{}
	for _, p := range fields {
		if !connection.ValidExternalID(p.Name) || seen[p.Name] || p.Max < 0 || p.MaxBytes < 0 || p.MaxBytes > MaxEventBytes || len(p.Values) > 128 {
			return fault.New(diag.InvalidArgument, diag.HostInvalid, "parameter")
		}
		if !slices.Contains([]tool.ParameterKind{tool.Text, tool.SingleLineText, tool.TextList, tool.LiteralPath, tool.ObjectList, tool.Integer, tool.Boolean}, p.Kind) {
			return fault.New(diag.InvalidArgument, diag.HostInvalid, "parameter kind")
		}
		for _, value := range p.Values {
			body, err := json.Marshal(map[string]string{p.Name: value})
			if err != nil {
				return err
			}
			if _, err := tool.ValidateArguments(tool.Definition{Parameters: []tool.Parameter{p}}, body); err != nil {
				return fault.New(diag.InvalidArgument, diag.HostInvalid, "unusable parameter enum")
			}
		}
		if err := checkParameters(p.Fields, depth+1); err != nil {
			return err
		}
		seen[p.Name] = true
	}
	return nil
}
func (r *Registry) Catalog() (Connection, Registration) {
	r.mu.Lock()
	c, v := r.connection, r.registration
	r.mu.Unlock()
	// Registration owns immutable values. Copy outside the lock so slow readers
	// do not block response delivery or replacement of the current connection.
	v.Models = slices.Clone(v.Models)
	for i := range v.Models {
		v.Models[i] = cloneModel(v.Models[i])
	}
	v.Tools = slices.Clone(v.Tools)
	for i := range v.Tools {
		v.Tools[i] = v.Tools[i].Clone()
	}
	return c, v
}
func (r *Registry) Model(ref connection.ExternalRef) (Connection, Model, error) {
	r.mu.Lock()
	c, v := r.connection, r.registration
	r.mu.Unlock()
	if c.ID == "" || c.App != ref.App || c.Version != ref.Version {
		return Connection{}, Model{}, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	for _, m := range v.Models {
		if m.Ref == ref.Ref {
			return c, cloneModel(m), nil
		}
	}
	return Connection{}, Model{}, fault.New(diag.NotFound, diag.HostInvalid, "model reference")
}

func cloneModel(m Model) Model {
	if m.Info.ThoughtSummary != nil {
		m.Info.ThoughtSummary = new(*m.Info.ThoughtSummary)
	}
	if m.Info.Reasoning != nil {
		v := *m.Info.Reasoning
		v.Levels = slices.Clone(v.Levels)
		if v.DefaultOn != nil {
			v.DefaultOn = new(*v.DefaultOn)
		}
		m.Info.Reasoning = &v
	}
	return m
}

func (r *Registry) Selection(ref connection.ExternalRef) (connection.Selection, error) {
	_, m, err := r.Model(ref)
	if err != nil {
		return connection.Selection{}, err
	}
	report := &identity.Report{}
	report.Add("external_host", "upstream", m.Source)
	return connection.Selection{External: &ref, Connection: ref.Connection(), Model: m.Info.ID, Details: &m.Info, Identity: report}, nil
}
