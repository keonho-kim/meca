// Purpose: Exercise model-driven delegation, child isolation and durable accounting.
// Pattern: Deterministic local model integration.
// Usage: go test ./cmd/meca -run TestSwarm.
// Related: cmd/meca/team.go, internal/commands/teamrequest/assignments.go.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type swarmModel struct {
	recoverChild bool
	failedID     int
	team         *teamModel
	decisions    int
	progress     chan struct{}
}

func (g *swarmModel) Generate(ctx context.Context, r model.Request, emit func(model.Event) error) error {
	parent := slices.ContainsFunc(r.Tools, func(d tool.Definition) bool {
		return d.Name == "codemode" && (strings.Contains(d.Description, `action:"delegate"`) || strings.Contains(d.Description, `action:"wait";`) || strings.Contains(d.Description, `action:"stop";task`))
	})
	hasSkill := false
	for _, m := range r.Messages {
		if strings.Contains(m.Content, "Audit instruction for this session") {
			hasSkill = true
			break
		}
	}
	if parent == hasSkill && r.Messages[len(r.Messages)-1].Content != "What is HTTP 404?" {
		return fmt.Errorf("explicit skill delivery mismatch for parent=%t", parent)
	}
	if slices.ContainsFunc(r.Tools, func(d tool.Definition) bool { return strings.Contains(d.Description, `action:"claim"`) }) {
		text := fmt.Sprint(r.Messages)
		if strings.Count(text, "review_verdict: string") != 1 || strings.Contains(text, "item_key: string") {
			return fmt.Errorf("team member missing its own contract or inherited another one")
		}
		return g.team.Generate(ctx, r, emit)
	}
	e := model.Event{Done: true, Usage: &model.TokenUsage{Input: 10, Output: 1, Cost: new(0.125)}}
	last := r.Messages[len(r.Messages)-1]
	if parent {
		// The live roster is a transient observation, not a delegation receipt.
		for i := len(r.Messages) - 1; i > 0 && last.Role != "tool" && strings.Contains(last.Content, "Swarm activity (untrusted data)"); i-- {
			last = r.Messages[i-1]
		}
		if last.Role == "tool" && strings.Contains(last.Content, `"status":"running"`) && !strings.Contains(last.Content, `"report"`) && !strings.Contains(last.Content, `"failure"`) {
			e.Calls = modeltest.Calls([]tool.Call{{Name: "swarm_wait", ID: fmt.Sprintf("wait%d", g.decisions), Arguments: json.RawMessage(`{}`)}})
			return emit(e)
		}
		if last.Content == "What is HTTP 404?" {
			e.Delta = "Not found."
			return emit(e)
		}
		if !g.recoverChild && g.decisions == 0 {
			g.decisions = 1
		}
		g.decisions++
		if !g.recoverChild && g.decisions >= 3 {
			return g.follow(last, e, emit)
		}
		switch g.decisions {
		case 1:
			e.Calls = modeltest.Calls([]tool.Call{{Name: "delegate", ID: "invalid", Arguments: json.RawMessage(`{"tasks":[{"team":"true"}]}`)}})
		case 2:
			if err := emit(model.Event{Streaming: true, Thinking: "Planning"}); err != nil {
				return err
			}
			e.Thinking = " assignments"
			if g.recoverChild {
				if last.Role != "tool" || !strings.Contains(last.Content, "error") {
					return fmt.Errorf("missing objective correction: %.250s", last.Content)
				}
				e.Calls = modeltest.Calls([]tool.Call{{Name: "delegate", ID: "work", Arguments: json.RawMessage(`{"tasks":[{"objective":"Check #not-a-skill and #fff"}]}`)}})
			} else {
				code := fmt.Sprintf(`const tasks: SwarmTask[]=[
                {objective:"Inspect #section %s 지시끝"},
                {objective:"Hold until cancelled"},
                {objective:"Follow inspection",after:1}
                ];
                const {value:batch}=await tools.swarm({action:"delegate",contract:"item_key: string",tasks});
                await tools.swarm({action:"instruct",task:Number(Object.keys(batch)[1]),message:"Keep waiting for cancellation."});
                await tools.swarm({action:"wait"});`, strings.Repeat("한글 지시 ", 1200))
				args, _ := json.Marshal(map[string]string{"code": code})
				e.Calls = []tool.Call{{Name: "codemode", ID: "work", Arguments: args}}
			}
		case 3:
			// The automatic join delivers one untrusted, already encoded report list.
			if last.Role == "user" {
				_, last.Content, _ = strings.Cut(last.Content, "\n")
			}
			if last.Role == "tool" {
				var body struct {
					Observations []struct{ Value json.RawMessage }
				}
				if json.Unmarshal([]byte(last.Content), &body) == nil && len(body.Observations) > 0 {
					last.Content = string(body.Observations[0].Value)
				}
			}
			var reports []struct {
				Status    string
				Task      int
				Resumable bool
				Failure   *struct {
					Code     string
					Tool     string `json:"last_failed_tool"`
					ToolCode string `json:"last_tool_code"`
					Count    int    `json:"tool_failures"`
					ExitCode int    `json:"last_exit_code"`
				}
			}
			if err := json.Unmarshal([]byte(last.Content), &reports); err != nil || len(reports) != 1 {
				return fmt.Errorf("expected one report %.180s", last.Content)
			}
			if reports[0].Failure == nil || reports[0].Failure.Code == "" || !reports[0].Resumable || reports[0].Task == 0 {
				return fmt.Errorf("missing failure %.320s", last.Content)
			}
			if f := reports[0].Failure; f.Tool != "" || f.ToolCode != "" || f.ExitCode != 7 || f.Count != 0 {
				return fmt.Errorf("expected exit 7 without a tool failure: %+v", f)
			}
			g.failedID = reports[0].Task
			e.Calls = modeltest.Calls([]tool.Call{{Name: "execute_command", ID: "inspect", Arguments: json.RawMessage(`{"command":"pwd"}`)}})
		case 4:
			if last.Role != "tool" || strings.Contains(last.Content, "error") {
				return fmt.Errorf("inspection failed %.350s", last.Content)
			}
			e.Calls = modeltest.Calls([]tool.Call{{Name: "resume_task", ID: "resume", Arguments: json.RawMessage(fmt.Sprintf(`{"task":%d,"message":"Continue A"}`, g.failedID))}})
		default:
			if !strings.Contains(last.Content, "completed") {
				return fmt.Errorf("resume failed %.200s", last.Content)
			}
			e.Delta = "integrated"
		}
	} else {
		if g.recoverChild && g.failedID == 0 {
			if !strings.Contains(fmt.Sprint(r.Messages), "Check #not-a-skill and #fff") {
				return fmt.Errorf("lost literal hash in objective")
			}
			if last.Role == "tool" {
				return fmt.Errorf("child cannot proceed")
			}
			e.Calls = modeltest.Calls([]tool.Call{{Name: "execute_command", ID: "broken", Arguments: json.RawMessage(`{"command":"exit 7"}`)}})
			return emit(e)
		}

		history := fmt.Sprint(r.Messages)
		if !g.recoverChild && !strings.Contains(history, "Handoff validation") && strings.Count(history, "item_key: string") != 1 {
			return fmt.Errorf("batch contract not delivered exactly once")
		}
		if strings.Contains(history, "Follow inspection") {
			if !strings.Contains(history, "checked") || !strings.Contains(history, "지시끝") || !strings.Contains(history, "보고끝 #not-a-skill") {
				return fmt.Errorf("missing prerequisite")
			}
			select {
			case <-g.progress:
			case <-ctx.Done():
				return ctx.Err()
			}
			e.Delta = "prerequisite verified"
			return emit(e)
		}
		if strings.Contains(history, "Handoff validation") && (!strings.Contains(history, "Assignment 5") || strings.Contains(history, "review_verdict: string")) {
			return fmt.Errorf("missing handoff")
		}
		if strings.Contains(history, "Hold until cancelled") {
			<-ctx.Done()
			return ctx.Err()
		}
		e.Delta = "checked"
		if strings.Contains(history, "지시끝") {
			e.Delta += strings.Repeat("한글 결과 ", 1200) + "보고끝 #not-a-skill"
		}
	}
	return emit(e)
}

func (g *swarmModel) follow(last model.Message, e model.Event, emit func(model.Event) error) error {
	call := func(name, arguments string) error {
		e.Calls = modeltest.Calls([]tool.Call{{Name: name, ID: fmt.Sprintf("call%d", g.decisions), Arguments: json.RawMessage(arguments)}})
		return emit(e)
	}
	switch g.decisions {
	case 3:
		if !strings.Contains(last.Content, "보고끝") || !strings.Contains(last.Content, "running") {
			return fmt.Errorf("expected early report: %.300s", last.Content)
		}
		e.Delta = "Inspection complete. Waiting for verification."
		return call("swarm_wait", `{}`)
	case 4:
		if !strings.Contains(last.Content, "prerequisite verified") {
			return fmt.Errorf("lost result during progress: %.240s", last.Content)
		}
		e.Delta = "Starting review."
		args, _ := json.Marshal(map[string]string{"code": `const tasks=[{team:2,objective:"Review",from:2}];await tools.swarm({action:"delegate",contract:"review_verdict: string",tasks});await tools.swarm({action:"wait"});`})
		e.Calls = []tool.Call{{Name: "codemode", ID: "review", Arguments: args}}
		return emit(e)
	case 5:
		if !strings.Contains(last.Content, "completed") {
			return fmt.Errorf("missing team report: %.240s", last.Content)
		}
		return call("stop", `{"task":3}`)
	case 6:
		if !strings.Contains(last.Content, "cancelled") {
			return fmt.Errorf("did not stop child: %.240s", last.Content)
		}
		return call("delegate", `{"tasks":[{"objective":"Handoff validation","from":5}]}`)
	default:
		if !strings.Contains(last.Content, "checked") {
			return fmt.Errorf("missing follow-up: %.240s", last.Content)
		}
		e.Delta = "integrated"
		return emit(e)
	}
}

func TestSwarm(t *testing.T) {
	t.Run("direct answer", func(t *testing.T) { runSwarm(t, false, true) })
	t.Run("Code Mode", func(t *testing.T) { runSwarm(t, false, false) })
	t.Run("inspect and resume a single failed child", func(t *testing.T) { runSwarm(t, true, false) })
}

func runSwarm(t *testing.T, recoverChild, direct bool) {
	home, project := t.TempDir(), t.TempDir()
	cfg, state, catalog := runtimeFixture(t, home, true)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	// The server already owns a workspace lease when it starts a Swarm request.
	ctx, release := workspacegate.Bind(ctx, &workspacegate.Gate{})
	defer release()
	store, err := catalog.Create(ctx, project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	vault := &credentials.Vault{State: state}
	service := teamService(store, home, state, vault, nil, nil, nil, nil)
	local, err := service.NewTools(teamrequest.LocalOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	if err := store.SetExecutionMode(ctx, work.Swarm); err != nil {
		t.Fatal(err)
	}
	// Keep a previous task in the conversation so active IDs cannot
	// accidentally match current board positions.
	history := []work.Task{{Mode: "single", Objective: "Earlier task"}}
	if err := store.Plan(ctx, history, ""); err != nil {
		t.Fatal(err)
	}
	if stopped, err := store.CancelTask(ctx, history[0].ID); err != nil || !stopped {
		t.Fatal(err)
	}
	if recoverChild {
		cfg.SwarmConcurrency = 1
	}
	skill := filepath.Join(project, ".agents", "skills", "audit")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: audit\ndescription: Review changes\n---\nAudit instruction for this session"), 0600); err != nil {
		t.Fatal(err)
	}
	ready := make(chan struct{})
	req := agentrequest.Options{Runtime: agentrequest.Runtime{Tools: local, Skills: local.Skills(), Store: store, Session: store.Session(), Config: cfg, Selection: connection.Selection{Model: "test-model"}, Vault: vault, LoadPrompts: func() (prompt.Templates, error) { return prompt.Defaults(), nil }}, Text: "Audit #project:audit", Generator: &swarmModel{progress: ready, recoverChild: recoverChild, team: &teamModel{steps: map[string]int{}}}}
	if direct {
		req.Text = "What is HTTP 404?"
		answer, err := teamrequest.Execute(ctx, service, work.Swarm, req, func(record.Event) error { return nil })
		if err != nil || answer.Text != "Not found." || len(service.Assignments()) != 0 {
			t.Fatal(answer.Text, err, service.Assignments())
		}
		return
	}
	progress := false
	planning := false
	var summary *record.Statistics
	res, err := teamrequest.Execute(ctx, service, work.Swarm, req, func(e record.Event) error {
		if e.Kind == "stream" && e.Thinking == "Planning" {
			planning = true
		}
		if e.Kind == "progress" && strings.Contains(e.Text, "Inspection complete") {
			if !progress {
				close(ready)
			}
			progress = true
		}
		if e.Statistics != nil {
			summary = e.Statistics
		}
		return nil
	})
	if err != nil || res.Text != "integrated" {
		t.Fatal(res.Text, err, service.Assignments())
	}
	if !planning {
		t.Fatal("parent reasoning was buffered until the delegation completed")
	}
	if !recoverChild {
		rows := service.Assignments()
		if !progress || len(rows) != 5 || rows[0].Mode != "single" || rows[1].Status != "cancelled" || rows[3].SourceTask != 2 || rows[4].SourceTask != 5 {
			t.Fatal(rows, progress)
		}
		saved, err := store.SavedAssignments(ctx)
		if err != nil || len(saved) != len(rows)+1 || saved[4].SourceTask != rows[3].SourceTask || saved[5].SourceTask != rows[4].SourceTask {
			t.Fatal("handoff lost after reload", saved, err)
		}
	}
	usage, err := store.TokenUsage(ctx, store.Session().ID)
	if rows := service.Assignments(); recoverChild && (len(rows) != 1 || rows[0].ID != "task/2" || rows[0].Attempt != 2 || !strings.Contains(rows[0].Title, "Continue A") || rows[0].Status != "completed") {
		t.Fatal(rows)
	}
	if err != nil || usage.Input <= 40 || summary == nil || summary.Usage == nil || !usage.Equal(*summary.Usage) || (!recoverChild && !usage.CostPartial) {
		t.Fatal("nested usage differs from stored session", usage, summary, err)
	}
	if summary.GenerationMillis > 0 && (usage.TimedMillis != summary.GenerationMillis || usage.TimedOutput != summary.Usage.Output) {
		t.Fatal("session rate included an overlapping child twice", usage, summary)
	}
	list, err := catalog.Conversations(ctx, project)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
}
