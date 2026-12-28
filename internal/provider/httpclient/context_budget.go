// Purpose: Apply the configured context budget without modifying discovered server metadata.
// Pattern: Request-local projection.
// Usage: Setup sets the budget before ownership transfer; Generate resolves effective limits.
// Related: internal/provider/httpclient/client.go, internal/provider/connection/context.go.
package httpclient

import (
	"context"
	"time"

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

func (c *Client) effectiveModel(ctx context.Context) (*connection.ModelInfo, bool) {
	info := connection.ModelInfo{}
	if c.modelInfo != nil {
		info = *c.modelInfo
	}
	if window, live := c.LiveContextWindow(ctx); live {
		info.ContextWindow = window
		return &info, true
	}
	info.ContextWindow = connection.EffectiveContextLength(c.contextLength, c.connection.Kind.ContextWindow(info.ContextWindow))
	return &info, false
}

// LiveContextWindow also sizes manual compaction before it selects history.
// A live provider can have no loaded instance, in which case zero clears
// the setup snapshot. Overlapping requests share only the in-flight lookup.
func (c *Client) LiveContextWindow(ctx context.Context) (int, bool) {
	if c.modelInfo == nil || (c.connection.Kind != connection.LMStudio && c.connection.Kind != connection.Ollama) {
		return 0, false
	}
	window, err, _ := c.loaded.Do(c.modelInfo.ID, func() (any, error) {
		// Bound optional discovery independently of long generation retries.
		lookup, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		d := c.Discovery()
		return d.LoadedWindow(lookup, c.modelInfo.ID)
	})
	reported := 0
	if err == nil {
		reported = window.(int)
	}
	return connection.EffectiveContextLength(c.contextLength, reported), true
}

// Keep a local planning allowance even when the API sizes the response.
// On OpenRouter an unnecessary max_tokens also narrows the eligible routes.
func (c *Client) providerSizesOutput(r modelapi.Request, window int) bool {
	if r.MaxOutput != 0 || r.OutputContextPercent != 0 || r.AutoOutput.Refitting {
		return false
	}
	switch c.connection.Kind {
	case connection.LMStudio:
		return window == 0
	case connection.OpenAI, connection.OpenRouter, connection.Gemini:
		if c.contextLength == 0 {
			return true
		}
		return c.modelInfo != nil && c.modelInfo.ContextWindow > 0 && c.contextLength >= c.modelInfo.ContextWindow
	}
	return false
}
