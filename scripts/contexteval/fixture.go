// Purpose: Limit evaluation Code Mode to computation and immutable in-memory fixture reads.
// Pattern: Capability-restricted host boundary.
// Usage: evaluate executes model calls through executeFixture; no files or network are exposed.
// Related: scripts/contexteval/evaluate.go, internal/tools/codemode/runtime.go.
package main

import (
	"context"
	"encoding/json"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

const fixtureRead = `const {result} = JSON.parse(await tools.read_fixture({path:'fixture'})); return result;`

func fixtureTool() toolapi.Definition {
	return toolapi.Definition{Name: "read_fixture", Native: true, ResultType: "string",
		Description: "Read the original JSON string from memory. " + fixtureRead,
		Parameters:  []toolapi.Parameter{{Name: "path", Kind: toolapi.Text, Required: true, MaxBytes: 64}}}
}

func executeFixture(ctx context.Context, c evalCase, call toolapi.Call, s *sample) (string, error) {
	var args codemode.Program
	if call.Name != codemode.Name || json.Unmarshal(call.Arguments, &args) != nil {
		return "", faults.Errorf(diag.ContextEvalCall, call.Name)
	}
	s.Trace = append(s.Trace, args.Code)
	result, cause := args.Run(ctx, []toolapi.Definition{fixtureTool()}, func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
		for len(calls) > 0 {
			pending := calls[0]
			calls = calls[1:]
			if pending.Name != "read_fixture" {
				return faults.Errorf(diag.ContextEvalCall, pending.Name)
			}
			s.ToolCalls++
			value, err := json.Marshal(c.body)
			if err != nil {
				return err
			}
			next, err := deliver(pending.ID, codemode.Reply{Value: value})
			if err != nil {
				return err
			}
			calls = append(calls, next...)
		}
		return nil
	})
	if cause != nil {
		s.Trace = append(s.Trace, cause.Error())
		s.ToolFailures++
		failure, err := json.Marshal(map[string]string{"status": "error", "error": cause.Error()})
		return string(failure), err
	}
	return envelope(string(result.Value)), nil
}

func evaluationRequest(model string, c evalCase, body, prefix string) modelapi.Request {
	args, _ := json.Marshal(map[string]string{"code": fixtureRead})
	catalog := codemode.Catalog{Tools: []toolapi.Definition{fixtureTool()}}
	return modelapi.Request{ModelID: model, MaxOutput: 16384, Temperature: new(0.0), Thinking: new(false), Tools: []toolapi.Definition{catalog.SizedDefinition(catalog.DefinitionBytes())}, Messages: []modelapi.Message{
		{Role: "system", Content: "Read the observed tool result carefully. Answer the question using all records. Output only the requested final JSON, without explanation or code fences. Each call has fresh variables. To read the original envelope use " + fixtureRead},
		{Role: "user", Content: prefix + "Inspect the following recorded tool result."},
		{Role: "assistant", Calls: []toolapi.Call{{ID: "observed", Name: "codemode", Arguments: args}}},
		{Role: "tool", ToolCallID: "observed", ToolName: "codemode", Content: body},
		{Role: "user", Content: c.question},
	}}
}
