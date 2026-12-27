// Purpose: Apply the configured context budget without modifying discovered server metadata.
// Pattern: Request-local projection.
// Usage: Setup sets the budget before ownership transfer; Generate resolves effective limits.
// Related: internal/provider/httpclient/client.go, internal/provider/connection/context.go.
package httpclient

import (
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

// SetContextLength is called before generation or transfer to a worker.
func (c *Client) SetContextLength(tokens int) error {
	if err := connection.CheckContextLength(tokens); err != nil {
		return err
	}
	c.contextLength = tokens
	return nil
}

func (c *Client) effectiveModel() *connection.ModelInfo {
	info := connection.ModelInfo{}
	if c.modelInfo != nil {
		info = *c.modelInfo
	}
	info.ContextWindow = connection.EffectiveContextLength(c.contextLength, c.connection.Kind.ContextWindow(info.ContextWindow))
	return &info
}

// Keep a local planning allowance even when the API sizes the response.
// On OpenRouter an unnecessary max_tokens also narrows the eligible routes.
func (c *Client) providerSizesOutput(r modelapi.Request) bool {
	if r.MaxOutput != 0 || r.OutputContextPercent != 0 || r.AutoOutput.Window > 0 {
		return false
	}
	switch c.connection.Kind {
	case connection.OpenAI, connection.OpenRouter, connection.Gemini:
		if c.contextLength == 0 {
			return true
		}
		return c.modelInfo != nil && c.modelInfo.ContextWindow > 0 && c.contextLength >= c.modelInfo.ContextWindow
	}
	return false
}
