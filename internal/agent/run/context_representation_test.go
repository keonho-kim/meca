// Purpose: Verify the model-token gate and preserve canonical Code Mode results and journal records.
// Pattern: Model-context integration tests.
// Usage: go test ./internal/agent/run -run TestContextRepresentation.
// Related: internal/agent/run/context_representation.go, internal/agent/run/codemode_test.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/context/representation"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

type representationGenerator struct {
	*generator
	before, after int
	err           error
	comparisons   int
}

func (g *representationGenerator) TokenComparisonEnabled() bool { return true }

func (g *representationGenerator) CompareTextTokens(ctx context.Context, model, before, after string) (int, int, error) {
	g.comparisons++
	if !representation.Equivalent(before, after) {
		return 0, 0, errors.New("candidate lost information")
	}
	return g.before, g.after, g.err
}

func TestContextRepresentationFailureStopsRemainingRun(t *testing.T) {
	g := &representationGenerator{err: errors.New("offline tokenizer")}
	s := &execution{runner: Runner{Model: "test-model", Generator: g}}
	text, _ := json.Marshal(strings.Repeat("<Panel>value</Panel>", 100))
	source := `{"status":"completed","result":` + string(text) + `}`
	for range 3 {
		if s.representToolResult(t.Context())(source) != source {
			t.Fatal("failed optional measurement changed the result")
		}
	}
	if g.comparisons != 1 {
		t.Fatal("unavailable feature continued processing the run", g.comparisons)
	}
}

func TestContextRepresentationAdoptionAndOriginalPreservation(t *testing.T) {
	output, _ := json.Marshal(map[string]any{"Status": "exited", "ExitCode": 0, "Stdout": strings.Repeat("<Panel a={x && y}>passed</Panel>\n", 200), "Stderr": "", "Truncated": false})
	value := string(output)
	for _, mode := range []string{"smaller", "larger", "error", "local"} {
		t.Run(mode, func(t *testing.T) {
			base := &generator{replies: []string{codeCall(`return (await tools.app({action:"inspect_fixture",args:{path:"a"}})).value;`), "done"}}
			g := &representationGenerator{generator: base, before: 1000, after: 500}
			if mode == "larger" {
				g.after = 1100
			}
			if mode == "error" {
				g.err = errors.New("offline tokenizer")
			}
			j := &journal{}
			r := fixture(base, &executor{outcomes: []toolapi.Result{{Content: []byte(value)}}}, j)
			r.Generator, r.Model = g, "test-model"
			if mode == "local" {
				r.Model = "another-model"
				r.Generator = base
			}
			if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, m := range base.requests[1].Messages {
				found = found || strings.Contains(m.Content, "<Panel")
			}
			if found != (mode == "smaller" || mode == "local") {
				t.Fatal("wrong adoption", mode)
			}
			originalFound := false
			for _, m := range j.messages {
				if strings.Contains(m.Content, "<Panel") {
					t.Fatal("canonical journal replaced by representation")
				}
				if m.Role == "tool" && m.ToolName == "codemode" {
					var envelope struct{ Result json.RawMessage }
					if json.Unmarshal([]byte(m.Content), &envelope) == nil && representation.Equivalent(string(envelope.Result), value) {
						originalFound = true
					}
				}
			}
			if !originalFound {
				t.Fatal("complete original did not survive Code Mode and persistence")
			}
			if mode != "local" && g.comparisons != 1 {
				t.Fatal("unexpected comparisons", g.comparisons)
			}
		})
	}
}
