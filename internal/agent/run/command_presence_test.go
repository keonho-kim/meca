// Purpose: Verify command completions during generation and preparation.
// Pattern: Model I/O integration tests.
// Usage: Runtime tests distinguish empty registries and pending completion ownership.
// Related: internal/agent/run/command_generation.go, internal/agent/run/commands.go.
package run

import (
	"context"
	"testing"

	model "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

type countedCommandQueries struct {
	*commandFixture
	collections int
}

func (e *countedCommandQueries) CollectCommands() ([]tool.CommandCompletion, error) {
	e.collections++
	return nil, nil
}

func TestModelIOCollectsPendingCommands(t *testing.T) {
	for _, tc := range []struct {
		name      string
		prepare   bool
		completed bool
		want      int
	}{
		{name: "empty registry"},
		{name: "response", completed: true, want: 1},
		{name: "preparation", prepare: true, completed: true, want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commands := &countedCommandQueries{commandFixture: &commandFixture{executor: &executor{}, completed: tc.completed}}
			s := execution{runner: Runner{Tools: commands}}
			var consume func(model.Event) error
			if !tc.prepare {
				consume = func(model.Event) error { return nil }
			}
			send := func(_ context.Context, emit func(model.Event) error) error {
				if (emit == nil) != tc.prepare {
					t.Error("unexpected emitter")
					return nil
				}
				if emit != nil {
					return emit(model.Event{Done: true})
				}
				return nil
			}
			err := s.observeModelIO(t.Context(), &decisionInput{}, send, consume)
			if err != nil || commands.collections != tc.want {
				t.Fatalf("collections=%d want=%d err=%v", commands.collections, tc.want, err)
			}
		})
	}
}
