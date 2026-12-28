// Purpose: Project selected model identity and declared controls into menu labels.
// Pattern: Presentation projection.
// Usage: Terminal menus pass an immutable selection snapshot and redactor.
// Related: internal/provider/identity/report.go, internal/tui/session/render_menu.go.
package model

import (
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/identity"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func identifiedName(selected connection.Selection, redact func(string) string) string {
	report := selected.Identity
	if report == nil || report.Unavailable || report.Incomplete || report.State() != "reported" {
		return ""
	}
	name := identity.Repository(report.Originals()[0])
	if name == selected.Model {
		return ""
	}
	return redact(name)
}

func identityLines(selected connection.Selection, contextLength int, redact func(string) string, lang locale.Language) []string {
	if selected.Model == "" {
		return []string{lang.Text("No model connected.")}
	}
	lines := []string{lang.Text("Requested model: ") + redact(selected.Model)}
	if contextLength > 0 {
		lines = append(lines, lang.Format("Configured context budget: %d tokens", contextLength))
	}
	if window := connection.EffectiveContextLength(contextLength, selected.ContextWindow()); window > 0 {
		lines = append(lines, lang.Format("Effective context budget: %d tokens", window))
	}
	if info := selected.Details; info != nil {
		lines = append(lines, lang.Format("Image input: %s", imageStatus(selected, lang)))
		if info.ImageInput.Detail != "" {
			lines = append(lines, redact(info.ImageInput.Detail))
		}
		if info.ContextWindow > 0 {
			lines = append(lines, lang.Format("Serving context limit: %d tokens", info.ContextWindow))
		} else {
			lines = append(lines, lang.Text("Serving context limit: not reported"))
		}
		if info.MaxInput > 0 {
			lines = append(lines, lang.Format("Input limit: %d tokens", info.MaxInput))
		}
		if info.MaxOutput > 0 {
			lines = append(lines, lang.Format("Output limit: %d tokens", info.MaxOutput))
		}
		if info.Notice != "" {
			lines = append(lines, redact(info.Notice))
		}
		if info.Reasoning != nil && info.Reasoning.Enabled() && !info.Reasoning.Off {
			lines = append(lines, lang.Text("Thinking OFF: unsupported (ON only)"))
		}
	}
	report := selected.Identity
	if report == nil {
		return append(lines, lang.Text("Identity unavailable. Reconnect to query."))
	}
	states := map[string]string{"reported": lang.Text("Server original declaration"), "ambiguous": lang.Text("Multiple models / dynamic routing"), "family": lang.Text("Family / architecture information only"), "unknown": lang.Text("Original model unidentified")}
	lines = append(lines, lang.Text("Identity: ")+states[report.State()])
	if report.Unavailable {
		lines = append(lines, lang.Text("Metadata unavailable (support, authorization, response or timeout)."))
		if report.Failure != "" {
			lines = append(lines, redact(report.Failure))
		}
	}
	if report.Incomplete {
		lines = append(lines, lang.Text("Some metadata could not be confirmed."))
	}
	control := lang.Text("Unsupported / unverified")
	if selected.ThinkingSupported {
		control = lang.Text("Available through server metadata / provider API")
	}
	lines = append(lines, lang.Text("Thinking ON/OFF: ")+control, lang.Text("Advertised Thinking options and verified controls are separate."), lang.Text("Server declarations do not guarantee weight identity."), "")
	for _, fact := range report.Facts {
		lines = append(lines, "  "+fact.Field+": "+redact(fact.Value), "    "+lang.Text("Source: ")+fact.Source)
	}
	return lines
}

func imageStatus(selected connection.Selection, lang locale.Language) string {
	if selected.Details == nil {
		return lang.Text("Unknown")
	}
	switch selected.Details.ImageInput.State {
	case "supported":
		return lang.Text("Supported")
	case "unsupported":
		return lang.Text("Unsupported")
	default:
		return lang.Text("Unknown")
	}
}
