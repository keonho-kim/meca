// Purpose: Bind a tool's nested text generation to its active dispatcher and model slot.
// Pattern: Request-scoped channel rendezvous.
// Usage: The MCP adapter requests samples only during an opted-in agent operation.
// Related: internal/agent/run/code_dispatch.go, internal/mcp/sampling.go.
package model

import "context"

type Sample struct {
	Context context.Context
	Request Request
	Reply   chan SampleResult
}
type SampleResult struct {
	Text, Model string
	Err         error
}
type sampleKey struct{}

func WithSamples(ctx context.Context, requests chan<- Sample) context.Context {
	return context.WithValue(ctx, sampleKey{}, requests)
}
func Samples(ctx context.Context) chan<- Sample {
	ch, _ := ctx.Value(sampleKey{}).(chan<- Sample)
	return ch
}
