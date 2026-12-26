// Purpose: Own the ordered picker IDs and reasoning options for first-party chat models.
// Pattern: Fixed provider catalog intersected with account-visible IDs.
// Usage: Update the constants and profiles together when a model series changes.
// Related: internal/provider/discovery/discovery.go, internal/provider/connection/reasoning_options.go.
package connection

import "strings"

const (
	gpt63Astra = "gpt-6.3-astra"
	gpt62Astra = "gpt-6.2-astra"
	gpt62Sol   = "gpt-6.2-sol"
	gpt61Terra = "gpt-6.1-terra"
	gpt61Sol   = "gpt-6.1-sol"
	gpt6Luna   = "gpt-6-luna"
	gpt6Sol    = "gpt-6-sol"
	gpt6Astra  = "gpt-6-astra"

	geminiHelium    = "gemini-helium"
	gemini4Helium   = "gemini-4-helium"
	gemini4Neon     = "gemini-4-neon"
	gemini4Hydrogen = "gemini-4-hydrogen"
	gemini4Carbon   = "gemini-4-carbon"

	claudeOpus56   = "claude-opus-5-6"
	claudeSonnet56 = "claude-sonnet-5-6"
)

// This order is shared by the terminal and WebUI, including search results.
func chatIDs(kind ProviderKind) []string {
	switch kind {
	case OpenAI:
		return []string{gpt63Astra, gpt62Astra, gpt62Sol, gpt61Terra, gpt61Sol, gpt6Luna, gpt6Sol, gpt6Astra}
	case Gemini:
		return []string{geminiHelium, gemini4Helium, gemini4Neon, gemini4Hydrogen, gemini4Carbon}
	case Claude:
		return []string{claudeOpus56, claudeSonnet56}
	default:
		return nil
	}
}

func chatReasoning(kind ProviderKind, id string) Reasoning {
	if kind == Gemini {
		id = strings.TrimPrefix(id, "models/")
	}
	switch kind {
	case OpenAI, Claude:
		for _, name := range chatIDs(kind) {
			if name == id {
				return Reasoning{On: true, Off: id == gpt61Terra || id == gpt6Luna || id == gpt6Sol, Levels: []string{"low", "medium", "high", "xhigh", "max"}}
			}
		}
	case Gemini:
		switch id {
		case geminiHelium, gemini4Helium:
			return Reasoning{On: true, Levels: []string{"minimal", "low", "medium", "high", "xhigh"}}
		case gemini4Hydrogen, gemini4Neon:
			return Reasoning{On: true, Levels: []string{"low", "medium", "high", "xhigh"}}
		case gemini4Carbon:
			return Reasoning{On: true, Levels: []string{"low", "medium", "high"}}
		}
	}
	return Reasoning{}
}

// WithChatCapabilities preserves explicit provider declarations for the selected model.
func WithChatCapabilities(kind ProviderKind, info ModelInfo) ModelInfo {
	defaults := chatReasoning(kind, info.ID)
	if !defaults.Enabled() {
		return info
	}
	// The Models API lists IDs only. All OpenAI entries in this catalog
	// share these published limits. Never infer them for arbitrary aliases.
	if kind == OpenAI {
		if info.ContextWindow == 0 {
			info.ContextWindow = 1_050_000
		}
		if info.MaxOutput == 0 {
			info.MaxOutput = 128_000
		}
	}
	if !info.ImageInput.Known() {
		info.ImageInput = DeclaredImageInput(true, "Provider model specification")
	}
	if info.Reasoning == nil && (kind != Gemini || info.ThoughtSummary == nil || *info.ThoughtSummary) {
		info.Reasoning = &defaults
	}
	return info
}

// ChatSuggestions only filters the picker. Stored and manual IDs keep their lookup path.
func ChatSuggestions(kind ProviderKind, models []ModelInfo) []ModelInfo {
	ids := chatIDs(kind)
	visible := make([]ModelInfo, 0, min(len(models), len(ids)))
	for _, id := range ids {
		for i := range models {
			if models[i].ID == id {
				visible = append(visible, WithChatCapabilities(kind, models[i]))
				break
			}
		}
	}
	return visible
}
