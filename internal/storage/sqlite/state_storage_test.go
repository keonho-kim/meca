// Purpose: Verify checkpoint replacement, recovery and export.
// Pattern: Persistence integration tests.
// Usage: go test ./internal/storage/sqlite -run TestCanonical.
// Related: internal/storage/sqlite/run_state.go, internal/storage/sqlite/context.go, internal/storage/sqlite/export.go.
package sqlite

import (
	"bytes"
	"context"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestCanonicalRunStateReplacesSnapshots(t *testing.T) {
	s := testStore(t)
	ctx, id := context.Background(), s.Session().ID
	cp := runrecord.Checkpoint{ID: "run_test", Objective: "work", Status: runrecord.Running, Phase: "decision", InstructionsDigest: strings.Repeat("a", 64)}
	for i, name := range []string{"first.go", "second.go"} {
		cp.ModelCalls = i
		cp.Work.Files = append(cp.Work.Files, toolapi.FileFact{Path: name, Version: "v1"})
		if err := s.RecordEvent(ctx, id, runrecord.Event{Kind: "run_checkpoint", RunID: cp.ID, Checkpoint: &cp}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.LatestRun(ctx, id)
	if err != nil || got.ModelCalls != 1 || len(got.Work.Files) != 2 {
		t.Fatalf("state lost: %+v %v", got, err)
	}
	cp.Phase = "finished"
	cp.Status = runrecord.Answered
	if err = s.RecordEvent(ctx, id, runrecord.Event{Kind: "run_checkpoint", RunID: cp.ID, Checkpoint: &cp}); err != nil {
		t.Fatal(err)
	}
	var exported bytes.Buffer
	if err = s.Export(ctx, id, &exported); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(exported.String(), "second.go") {
		t.Fatal("export lost canonical file facts")
	}
}

func TestCanonicalRunStateOrderingAndRollback(t *testing.T) {
	s := testStore(t)
	ctx, id := context.Background(), s.Session().ID
	cp := runrecord.Checkpoint{ID: "first", Objective: "work", Status: runrecord.Running, Phase: "decision", InstructionsDigest: strings.Repeat("a", 64)}
	for _, run := range []string{"first", "second", "first"} {
		cp.ID = run
		if err := s.RecordEvent(ctx, id, runrecord.Event{Kind: "run_checkpoint", Checkpoint: &cp}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.LatestRun(ctx, id)
	if err != nil || got.ID != "first" {
		t.Fatal("latest state did not follow committed updates", err)
	}
	cp.ModelCalls = 42
	updated := runrecord.Event{Kind: "run_checkpoint", Checkpoint: &cp}
	invalid := runrecord.Event{Kind: "usage"}
	if err = s.Commit(ctx, id, []runrecord.Entry{{Event: &updated}, {Event: &invalid}}); err == nil {
		t.Fatal("invalid journal group committed")
	}
	got, err = s.LatestRun(ctx, id)
	if err != nil || got.ModelCalls != 0 || got.ID != "first" {
		t.Fatal("state update escaped the failed transaction", err)
	}
}
