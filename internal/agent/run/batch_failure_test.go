// Purpose: Verify durable outcomes when tool execution or result delivery fails.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/agent/run.
// Related: internal/agent/run/batch_wave.go, internal/agent/run/batch.go, internal/agent/run/action_result.go.
package run

import (
	"context"
	"errors"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
)

func TestBatchFailureHasOneEventPerCall(t *testing.T) {
	calls := []toolapi.Call{
		batchCall("missing", "patch_file", map[string]any{"path": "missing", "diff": "@@\n-before\n+after"}),
		batchCall("other", "write_file", map[string]any{"path": "other", "content": "new"}),
	}
	r, _, _, j, _ := realBatchRunner(t, calls)
	if _, err := r.Run(context.Background(), "inspect files", emit); err != nil {
		t.Fatal(err)
	}
	outcomes := innerOutcomes(j)
	if len(outcomes) != 2 || outcomes[0].Kind != "tool_failed" || outcomes[1].Kind != "tool_skipped" {
		t.Fatalf("terminal events = %+v", outcomes)
	}
}

func TestAppliedEffectSurvivesResultDeliveryFailure(t *testing.T) {
	for _, interrupt := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		r, _, _, _, _ := realBatchRunner(t, nil)
		r.Generator = &generator{replies: []string{nativeCall("write_file", map[string]any{"path": "a", "content": "written"})}}
		sentinel := errors.New("display failed")
		result, err := r.Run(ctx, "write a", func(e runrecord.Event) error {
			if e.Kind == "tool_succeeded" {
				if interrupt {
					cancel()
					return ctx.Err()
				}
				return sentinel
			}
			return nil
		})
		cancel()
		if err == nil || len(result.Facts.Files) != 1 || !result.Facts.Files[0].Changed {
			t.Fatalf("lost applied effect: %+v %v", result, err)
		}
		if interrupt && result.End.Status != work.Interrupted || !interrupt && !errors.Is(err, sentinel) {
			t.Fatalf("lost failure kind: %+v %v", result, err)
		}
	}
}

type uncertainSkipJournal struct {
	*journal
	attempts int
}

func (j *uncertainSkipJournal) Commit(ctx context.Context, session string, entries []runrecord.Entry) error {
	for _, entry := range entries {
		if event := entry.Event; event != nil && event.Kind == "tool_skipped" && event.Call != nil && event.Call.Name == "write_file" {
			j.attempts++
			return errors.New("uncertain skipped-result commit")
		}
	}
	return j.journal.Commit(ctx, session, entries)
}

func TestCodeDoesNotRetryUncertainSkippedResult(t *testing.T) {
	g := &generator{replies: []string{codeCall(`return await Promise.all([
		tools.app({action:"inspect_fixture",args:{path:"a"}}), tools.io({action:"write",path:"b",content:"must not run"})
	]);`)}}
	e := &executor{outcomes: []toolapi.Result{{Failed: true, Content: []byte(`{}`)}}}
	j := &uncertainSkipJournal{journal: &journal{}}
	r := fixture(g, e, j.journal)
	r.Journal = j
	_, err := r.Run(t.Context(), "stop on failed read", emit)
	if !errors.Is(err, errRuntimeRecord) || j.attempts != 1 || e.executed != 1 {
		t.Fatalf("commit attempts=%d effects=%d error=%v", j.attempts, e.executed, err)
	}
}
