// Purpose: Project model settings into localized rows without owning the screen or active worker.
// Pattern: Settings presentation projection.
// Usage: The session renderer adds runtime activity, usage and command status before painting.
// Related: internal/tui/settings/model/form.go, internal/tui/view/settings.go.
package model

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

func (f *Form) Display(w, contextLength int, language locale.Language, redact func(string) string) view.SettingsDisplay {
	options := f.Options()
	providers := connection.Providers()
	providerNames := make([]string, len(providers))
	for i, p := range providers {
		providerNames[i] = p.Label
	}
	key := strings.Repeat("*", utf8.RuneCountInString(f.Credential.String()))
	c, _ := f.Connection()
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
		thinking = append(thinking, "DEFAULT")
		selectedThinking = 0
	}
	if options.Enabled() {
		if f.Thinking != nil && *f.Thinking {
			selectedThinking = len(thinking)
		}
		thinking = append(thinking, "ON")
	}
	if options.Off {
		if f.Thinking != nil && !*f.Thinking {
			selectedThinking = len(thinking)
		}
		thinking = append(thinking, "OFF")
	}
	efforts := slices.Clone(options.Levels)
	if f.Effort == "" {
		efforts = append([]string{"DEFAULT"}, efforts...)
	}
	thinkingHint := ""
	if options.Enabled() && !options.Off {
		thinkingHint = "(" + language.Text("OFF unavailable") + ")"
	}
	rows := []view.SettingRow{
		{Label: "Provider", Values: providerNames, Selected: f.Provider},
		{Label: "Base URL", Value: redact(f.Endpoint.String())},
		{Label: "API Key", Value: key},
		{Label: "Mode", Values: []string{language.Text("Standard (Balanced)"), language.Text("Fastest (Nitro)"), language.Text("Cheapest (Floor)")}, Selected: f.route},
		{Label: "Model ID", Value: redact(f.Name.String())},
		{Label: "thinking", Values: thinking, Selected: selectedThinking, Hint: thinkingHint},
		{Label: "effort", Values: efforts, Selected: slices.Index(efforts, f.Effort)},
		{Label: "Save destination", Values: []string{language.Text("Current session"), language.Text("Global override")}, Selected: 0},
		{Label: "Model information", Value: "→"},
		{Label: "Connection diagnostics", Value: "→"},
	}
	rows[Name].Hint = language.Format("Image input: %s", imageStatus(f.Selection(), language))
	if f.Effort == "" {
		rows[Effort].Selected = 0
	}
	if f.Global {
		rows[Destination].Selected = 1
	}
	for i := range rows {
		rows[i].Label = language.Text(rows[i].Label)
	}
	selected := f.Row
	if !f.openRouter() {
		rows = slices.Delete(rows, Routing, Routing+1)
		if selected > Routing {
			selected--
		}
	}
	display := view.SettingsDisplay{Title: language.Text("Model settings"), Language: language, Rows: rows, Selected: selected, Confirm: f.Confirm, Subject: redact(f.ModelID()), Annotation: identifiedName(f.Selection(), redact)}
	fieldX := view.SettingsValueColumn(w)
	if f.Editing && !f.Confirm {
		window := f.Editor().FieldWindow(w-fieldX, f.Row == Credential)
		display.Field = &window
	}
	if f.Editing && f.Row == Name && len(f.Hints) > 0 {
		display.Candidates = view.Candidates{Language: language, Open: true, Labels: f.Hints, Selected: f.Hint, Redact: redact}
		if f.Candidates != nil {
			display.Candidates.Detail = func(id string) string { return rates(f.Candidates[id].Listing) }
			display.Subject = language.Text("Input / Output · USD per 1M tokens")
			display.Annotation = ""
		}
	} else if price := f.Candidates[f.Name.String()].Listing; price != nil {
		display.Annotation = rates(price) + " · " + language.Text("Input / Output · USD per 1M tokens")
	}
	if f.Details {
		lines := viewport.Wrap(strings.Join(identityLines(f.Selection(), contextLength, redact, language), "\n"), w)
		f.DetailsOffset = min(f.DetailsOffset, max(0, len(lines)-1))
		display.Details = lines[f.DetailsOffset:]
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
