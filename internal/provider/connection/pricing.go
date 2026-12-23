// Purpose: Bind standard on-demand USD rates per million tokens to the selected model.
// Pattern: Provider pricing table.
// Usage: Resolve once at request admission. Provider-reported charges always take precedence.
// Related: internal/provider/connection/chat_catalog.go, internal/agent/model/cost.go.
package connection

import (
	"strings"

	"github.com/keonho-kim/meca/internal/agent/model"
)

// Pricing uses the public standard text rates. See docs/usage.md for sources and exclusions.
func (s Selection) Pricing() model.Pricing {
	p := model.Pricing{Provider: string(s.Connection.Kind), Model: s.Model}
	if s.External != nil {
		p.Provider = s.External.App
		return p
	}
	switch s.Connection.Kind {
	case OpenAI:
		switch s.Model {
		case gpt63Astra, gpt62Astra:
			p.Input, p.Cached, p.Output = 8, 0.4, 40
		case gpt62Sol, gpt61Sol:
			p.Input, p.Cached, p.Output = 2, 0.1, 10
		case gpt61Terra:
			p.Input, p.Cached, p.Output = 1, 0.05, 5
		case gpt6Luna:
			p.Input, p.Cached, p.Output = 0.1, 0.01, 0.5
		case gpt6Sol:
			p.Input, p.Cached, p.Output = 2, 0.2, 10
		case gpt6Astra:
			p.Input, p.Cached, p.Output = 10, 1, 50
		}
		p.Write, p.LongWrite, p.LongContext = p.Input*1.25, p.Input*2.5, 272000
	case Gemini:
		switch strings.TrimPrefix(s.Model, "models/") {
		case geminiHelium, gemini4Helium, gemini4Hydrogen:
			p.Input, p.Cached, p.Output = 1.5, 0.075, 7.5
		case gemini4Neon:
			p.Input, p.Cached, p.Output = 3, 0.15, 15
		case gemini4Carbon:
			p.Input, p.Cached, p.Output = 4, 0.2, 20
		}
	case Claude:
		switch s.Model {
		case claudeOpus56:
			p.Input, p.Cached, p.Output = 4, 0.2, 20
		case claudeSonnet56:
			p.Input, p.Cached, p.Output = 2, 0.1, 10
		}
		p.Write, p.LongWrite = p.Input*1.25, p.Input*2
	}
	return p
}
