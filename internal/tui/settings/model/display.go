// Purpose: Project model settings into localized rows without owning the screen or active worker.
// Pattern: Settings presentation projection.
// Usage: The session renderer adds command and lookup status before painting.
// Related: internal/tui/settings/model/form.go, internal/tui/view/settings.go.
package model

import (
	"slices"

	"strings"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (f *Form) Display(w, h, contextLength int, language locale.Language, redact func(string) string, diagnosticsReady bool) view.SettingsDisplay {
	options := f.Options()
	providers := connection.Providers()
	providerNames := make([]string, len(providers))
	for i, p := range providers {
		providerNames[i] = p.Label
	}
	key := strings.Repeat("*", min(12, f.Credential.Len()))
	selection := f.Selection()
	c := selection.Connection
	if key == "" {
		if c.CredentialRef != "" {
			key = language.Text("Saved encrypted")
		} else if name := c.EnvironmentKey(); name != "" {
			key = language.Text("Environment") + " · " + name
		}
	}
	thinking := []string{}
	selectedThinking := -1
	if f.Thinking == nil {
		thinking = append(thinking, language.Text("DEFAULT"))
		selectedThinking = 0
	}
	if options.Enabled() {
		if f.Thinking != nil && *f.Thinking {
			selectedThinking = len(thinking)
		}
		thinking = append(thinking, language.Text("ON"))
	}
	if options.Off {
		if f.Thinking != nil && !*f.Thinking {
			selectedThinking = len(thinking)
		}
		thinking = append(thinking, language.Text("OFF"))
	}
	efforts := slices.Clone(options.Levels)
	if f.Effort == "" {
		efforts = append([]string{language.Text("DEFAULT")}, efforts...)
	}
	thinkingHint := ""
	if options.Enabled() && !options.Off {
		thinkingHint = "(" + language.Text("OFF unavailable") + ")"
	}
	rows := []view.SettingRow{
		{Section: language.Text("Model connection"), Label: "Provider", Values: providerNames, Selected: f.Provider},
		{Label: "Base URL", Value: redact(f.Endpoint.String())},
		{Label: "API Key", Value: key},
		{Label: "Mode", Values: []string{language.Text("Standard (Balanced)"), language.Text("Fastest (Nitro)"), language.Text("Cheapest (Floor)")}, Selected: f.route},
		{Label: "Model ID", Value: redact(f.Name.String())},
		{Label: "thinking", Values: thinking, Selected: selectedThinking, Hint: thinkingHint},
		{Label: "effort", Values: efforts, Selected: slices.Index(efforts, f.Effort)},
		{Section: language.Text("Save and test"), Label: "Save destination", Values: []string{language.Text("Current session"), language.Text("Global override")}, Selected: 0},
		{Label: "Model information", Value: "→ " + language.Text("Open")},
		{Label: "Connection diagnostics", Value: language.Text("unavailable")},
	}
	if diagnosticsReady {
		rows[Diagnostic].Value = "→ " + language.Text("Run")
	}
	group := Name
	if f.openRouter() {
		group = Routing
	}
	rows[group].Section = language.Text("Model parameters")
	if f.Confirm {
		rows = rows[:Destination+1]
	}
	if f.Effort == "" {
		rows[Effort].Selected = 0
	}
	if f.Global {
		rows[Destination].Selected = 1
	}
	for i := range rows {
		rows[i].Label = language.Text(rows[i].Label)
	}
	selected := min(len(rows)-1, f.Row)
	if !f.openRouter() {
		rows = slices.Delete(rows, Routing, Routing+1)
		if selected > Routing {
			selected--
		}
	}
	budget := language.Text("Unknown")
	if window := connection.EffectiveContextLength(contextLength, selection.ContextWindow()); window > 0 {
		budget = language.Format("%d tokens", window)
	}
	display := view.SettingsDisplay{
		Language: language, Rows: rows, Selected: selected, Confirm: f.Confirm,
		Subject: redact(selection.Model), Annotation: identifiedName(selection, redact),
		Budget: budget,
		Vision: imageStatus(selection, language),
	}
	_, fieldWidth := view.SettingsField(w)
	if f.Editing && !f.Confirm {
		window := f.Editor().FieldWindow(fieldWidth, f.Row == Credential)
		display.Field = &window
	}
	if f.Editing && f.Row == Name && len(f.Models) > 0 {
		display.Candidates = view.Candidates{Language: language, Open: true, Labels: f.Hints, Selected: f.Hint, Redact: redact}
		if f.Candidates != nil {
			display.Candidates.Detail = func(id string) string { return rates(f.Candidates[id].Listing) }
		}
	} else if price := f.Candidates[f.Name.String()].Listing; price != nil {
		display.Price = rates(price)
	}
	if f.Details && !f.Confirm {
		width, page := view.SettingsDetails(w, h)
		lines := viewport.Wrap(strings.Join(identityLines(selection, contextLength, redact, language), "\n"), width)
		f.DetailsOffset = min(f.DetailsOffset, max(0, len(lines)-page))
		display.Details = lines[f.DetailsOffset:]
		display.DetailsOffset = f.DetailsOffset
	}
	return display
}

func rates(price *connection.ModelListing) string {
	if price == nil {
		return ""
	}
	usd := func(amount string) string {
		if amount == "" {
			return "—"
		}
		return "$" + amount
	}
	return usd(price.Input) + " / " + usd(price.Output)
}
