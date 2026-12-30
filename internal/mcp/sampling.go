// Purpose: Translate opt-in text sampling requests into isolated, budgeted generations.
// Pattern: SDK callback adapter.
// Usage: A connection may sample only while its originating agent tool call is active.
// Related: internal/agent/model/sampling.go, internal/mcp/extensions.go.
package mcp

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/model"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

//lint:ignore SA1019 Text sampling is required for opted-in servers within the SDK deprecation window.
func (r *Runtime) sample(ctx context.Context, c *connection, p *sdk.CreateMessageParams) (*sdk.CreateMessageResult, error) {
	r.mu.Lock()
	clock := c.caller(ctx)
	var active context.Context
	if clock != nil && clock.token != "" {
		active = clock.Context()
	}
	r.mu.Unlock()
	if p == nil || active == nil || model.Samples(active) == nil || p.MaxTokens < 1 || len(p.Messages) > 128 {
		return nil, invalid("sampling requires an active agent call")
	}
	total := len(p.SystemPrompt)
	req := model.Request{MaxOutput: int(min(p.MaxTokens, 4096)), Temperature: &p.Temperature}
	if total > 64<<10 {
		return nil, budget()
	}
	if p.SystemPrompt != "" {
		req.Messages = append(req.Messages, model.Message{Role: "system", Content: r.vault.Redact(p.SystemPrompt)})
	}
	for _, msg := range p.Messages {
		if msg == nil || msg.Role != "user" && msg.Role != "assistant" {
			return nil, invalid("sampling role")
		}
		t, ok := msg.Content.(*sdk.TextContent)
		if !ok || t == nil {
			return nil, invalid("text sampling only")
		}
		total += len(t.Text)
		if total > 64<<10 {
			return nil, budget()
		}
		req.Messages = append(req.Messages, model.Message{Role: string(msg.Role), Content: r.vault.Redact(t.Text)})
	}
	if len(p.Messages) == 0 {
		return nil, budget()
	}
	job := model.Sample{Context: active, Request: req, Reply: make(chan model.SampleResult, 1)}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-active.Done():
		return nil, active.Err()
	case model.Samples(active) <- job:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-active.Done():
		return nil, active.Err()
	case result := <-job.Reply:
		if result.Err != nil {
			return nil, failed(ctx, "sampling")
		}
		//lint:ignore SA1019 Reply with the same negotiated sampling contract.
		return &sdk.CreateMessageResult{Role: "assistant", Model: result.Model, Content: &sdk.TextContent{Text: r.vault.Redact(result.Text)}}, nil
	}
}
