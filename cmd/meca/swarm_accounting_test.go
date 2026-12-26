// Purpose: Check resumed Swarm usage and late completion handling.
// Pattern: Session lifecycle test.
// Usage: go test ./cmd/meca -run TestSwarmResume
// Related: internal/storage/sqlite/swarm.go.
package main

import (
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/work"
	"testing"
)

func TestSwarmResumeReplacesUsageAndRejectsStaleCompletion(t *testing.T) {
	ctx := t.Context()
	_, _, sessions := runtimeFixture(t, t.TempDir(), false)
	project := t.TempDir()
	parent, err := sessions.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	run := func(task work.Task) (string, string) {
		child, lease, generation, err := parent.OpenSwarmChild(ctx, task)
		if err != nil {
			t.Fatal(err)
		}
		id := child.Session().ID
		if err := child.Close(); err != nil {
			t.Fatal(err)
		}
		if err := lease.Close(); err != nil {
			t.Fatal(err)
		}
		return id, generation
	}
	id, first := run(work.Task{Mode: "single", Objective: "inspect"})
	if err := parent.FinishSwarmChild(ctx, id, first, "suspended", &model.TokenUsage{Input: 10}); err != nil {
		t.Fatal(err)
	}
	saved, err := parent.SuspendedTasks(ctx)
	if err != nil || len(saved) != 1 || saved[0].Session != id || saved[0].Objective != "inspect" {
		t.Fatal(saved, err)
	}
	load := func() work.Task {
		task, err := parent.LoadTask(ctx, saved[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	_, next := run(load())
	if err := parent.FinishSwarmChild(ctx, id, first, "completed", &model.TokenUsage{Input: 99}); err == nil {
		t.Fatal("accepted a stale report")
	}
	final := model.TokenUsage{Input: 15, Cost: new(0.25)}
	model.Pricing{Provider: "openrouter", Model: "child-model"}.Attribute(&final)
	if err := parent.FinishSwarmChild(ctx, id, next, "completed", &final); err != nil {
		t.Fatal(err)
	}
	done := load()
	if err := parent.AmendTask(ctx, done.ID, done.Attempt, "review"); err != nil {
		t.Fatal(err)
	}
	_, failed := run(load())
	if err := parent.FinishSwarmChild(ctx, id, failed, "failed", nil); err != nil {
		t.Fatal(err)
	}
	total, err := parent.TokenUsage(ctx, parent.Session().ID)
	if err != nil || total.Input != 15 || len(total.Costs) != 1 || total.Costs[0].USD != 0.25 || !total.CostPartial {
		t.Fatal(total, err)
	}
}
