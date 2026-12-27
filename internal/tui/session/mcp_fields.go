// Purpose: Keep form rows, secret masking and edit actions aligned by transport.
// Pattern: A single field order shared by rendering and keyboard dispatch.
// Usage: MCP form screens expose process arguments only for stdio servers.
// Related: internal/tui/session/mcp_view.go, internal/tui/session/mcp_form.go.
package session

import "github.com/keonho-kim/meca/internal/tui/view"

type mcpField uint8

const (
	fieldName mcpField = iota
	fieldScope
	fieldTarget
	fieldArgs
	fieldEnv
	fieldSecret
	fieldSampling
	fieldRoots
	fieldSave
)

func (m *mcpScreen) fields() []mcpField {
	if m.server.Transport == "stdio" {
		return []mcpField{fieldName, fieldScope, fieldTarget, fieldArgs, fieldEnv, fieldSecret, fieldSampling, fieldRoots, fieldSave}
	}
	return []mcpField{fieldName, fieldScope, fieldTarget, fieldSecret, fieldSampling, fieldRoots, fieldSave}
}

func (a *app) mcpFormRows() []view.MenuRow {
	m, t := &a.mcp, a.language.Text
	s := m.server
	scope := t("Project")
	if s.Scope == "global" {
		scope = t("Global")
	}
	target, secret := "URL", "Bearer / OAuth JSON"
	if s.Transport == "stdio" {
		target, secret = t("Command"), t("Secret")
	}
	mask := "—"
	if s.HasSecret || m.secret != "" {
		mask = "••••••"
	}
	toggle := func(v bool) string {
		if v {
			return t("ON")
		}
		return t("OFF")
	}
	fields := [...]view.MenuRow{
		fieldName:     {Label: t("Name"), Value: s.Name, Badge: s.Transport},
		fieldScope:    {Label: t("Scope"), Value: scope},
		fieldTarget:   {Label: target, Value: s.Target},
		fieldArgs:     {Label: t("Arguments") + " JSON", Value: m.args},
		fieldEnv:      {Label: t("Secret") + " env", Value: s.Env},
		fieldSecret:   {Label: secret, Value: mask},
		fieldSampling: {Label: "Sampling", Value: toggle(s.Sampling)},
		fieldRoots:    {Label: "Roots", Value: toggle(s.Roots)},
		fieldSave:     {Label: t("Save")},
	}
	order := m.fields()
	rows := make([]view.MenuRow, len(order))
	for i, k := range order {
		rows[i] = fields[k]
		if k != fieldSave && rows[i].Value == "" {
			rows[i].Value = "—"
		}
	}
	return rows
}
