// Purpose: Reuse completed Single and Team workers without replaying their first assignment.
// Pattern: Model-driven session integration over a private temporary journal.
// Usage: go test ./cmd/meca -run TestSwarmFollowup
// Related: internal/commands/teamrequest/resume.go, internal/storage/sqlite/task_lifecycle.go.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type followupModel struct {
	mu          sync.Mutex
	step, calls int
	authors     map[string]bool
}

func (g *followupModel) Generate(_ context.Context, r model.Request, emit func(model.Event) error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	e := model.Event{Done: true, Usage: &model.TokenUsage{Input: 10, Output: 1}}
	if isSwarmCoordinator(r) {
		g.step++
		var code string
		switch g.step {
		case 1:
			code = `await tools.swarm({action:"delegate",contract:"shared-marker",tasks:[{directory:"draft.v1",objective:"Draft one"},{team:2,objective:"Draft together"}]})`
		case 2:
			// The parent receives the answer once, without a second lookup.
			history := fmt.Sprint(r.Messages)
			if strings.Count(history, "draft-middle") != 1 || strings.Count(history, "end-of-draft") != 1 {
				return fmt.Errorf("missing or repeated child answer")
			}
			code = `if (Reflect.has(tools,"io") || Reflect.has(tools,"history")) throw Error("parent gained worker tools");
                await tools.swarm({action:"resume",task:1,message:"Revise draft one"});
                await tools.swarm({action:"resume",task:2,message:"Review together"})`
		case 3, 5:
			e.Delta = "integrated"
		case 4:
			code = `return await tools.swarm({action:"resume",task:2,message:"Deliver final work"})`
		default:
			return fmt.Errorf("unexpected parent retry")
		}
		if code != "" {
			args, _ := json.Marshal(map[string]string{"code": code})
			e.Calls = []tool.Call{{ID: fmt.Sprintf("work%d", g.step), Name: "codemode", Arguments: args}}
		}
	} else {
		history := fmt.Sprint(r.Messages)
		if !strings.Contains(history, "meca:backend") {
			return fmt.Errorf("missing skill catalog in child request")
		}
		name, err := scriptedPeerName(r)
		if err != nil {
			return err
		}
		if !strings.Contains(history, "shared-marker") {
			return fmt.Errorf("lost shared contract")
		}
		if g.step == 1 {
			if strings.Contains(history, "Draft one") == strings.Contains(history, "Draft together") {
				return fmt.Errorf("expected exactly one private assignment")
			}
			if !g.authors[name] {
				g.authors[name] = true
				args, _ := json.Marshal(map[string]string{"code": fmt.Sprintf(`if (agent.name!==%q) throw Error("identity mismatch");
                    const {value}=await tools.swarm({action:"status"});
                    return Object.values(value)[0].batch`, name)})
				e.Calls = []tool.Call{{ID: "addresses", Name: "codemode", Arguments: args}}
				return emit(e)
			}
			if !strings.Contains(history, "[1,2]") {
				return fmt.Errorf("batch addresses unavailable in own status")
			}
		} else if !g.authors[name] || !strings.Contains(history, "evidence-"+name) {
			return fmt.Errorf("missing private prior answer")
		}
		if g.step > 1 && strings.Contains(history, "Draft one") && !strings.Contains(history, "draft-middle") {
			return fmt.Errorf("resumed author lost the full draft")
		}
		e.Delta = "evidence-" + name
		if g.step == 1 && strings.Contains(history, "Draft one") {
			padding := strings.Repeat("part ", 4096)
			e.Delta += "\n" + padding + "draft-middle" + padding + "end-of-draft"
		}
	}
	return emit(e)
}

func TestSwarmFollowup(t *testing.T) {
	ctx := t.Context()
	home, project := t.TempDir(), t.TempDir()
	cfg, state, catalog := runtimeFixture(t, home, true)
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	vault := &credentials.Vault{State: state}
	gen := &followupModel{authors: map[string]bool{}}
	request := func(text string) {
		t.Helper()
		service := testWorkspace(t, home, state, store.Session().ProjectRoot, vault).Team(store, nil)
		local, err := service.NewTools(teamrequest.LocalOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		opts := agentrequest.Options{Runtime: agentrequest.Runtime{Tools: local, Skills: local.Skills(), Store: store, Session: store.Session(), Config: cfg, Selection: connection.Selection{Model: "test-model"}, Vault: vault, LoadPrompts: func() (prompt.Templates, error) { return prompt.Defaults(), nil }}, Text: text, Generator: gen}
		r, err := teamrequest.Execute(ctx, service, work.Swarm, opts, func(record.Event) error { return nil })
		if err != nil || r.Text != "integrated" {
			t.Fatal(err, r.Text)
		}
	}
	request("Create and review")
	first, err := store.LoadTask(ctx, 1)
	if err != nil || first.Attempt != 2 || first.State != "completed" || first.Objective != "Revise draft one" {
		t.Fatal(first, err)
	}
	pair, err := store.LoadTask(ctx, 2)
	if err != nil || pair.Attempt != 2 || pair.State != "completed" || pair.Members != 2 || pair.Report == 0 || len(gen.authors) != 3 {
		t.Fatal(pair, err, gen.authors)
	}
	request("Continue the review")
	next, err := store.LoadTask(ctx, 2)
	if err != nil || next.Session != pair.Session || next.Attempt != 3 || next.Report <= pair.Report || next.State != "completed" || next.Objective != "Deliver final work" {
		t.Fatal(next, err)
	}
	if n, err := store.LastTaskID(ctx); err != nil || n != 2 {
		t.Fatal("new assignment instead of a follow-up", n, err)
	}
	u, err := store.TokenUsage(ctx, store.Session().ID)
	if err != nil || u.Input != int64(gen.calls*10) || u.Output != int64(gen.calls) {
		t.Fatal("incorrect cumulative usage", u, gen.calls, err)
	}
}
