// Purpose: Coordinate skill reads, conflicting claims and dependent file work between peers.
// Pattern: Scripted two-member integration with real private databases and file tools.
// Usage: Command tests exercise coordination without model or network dependencies.
// Related: internal/runtime/workspace/team.go, internal/tools/team/work.go, internal/agent/team/observations.go.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type workTeamModel struct {
	mu                  sync.Mutex
	names               []string
	steps               map[string]int
	claimed, waiting    chan struct{}
	sawReady, sawResult bool
}

func (g *workTeamModel) Generate(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	id, err := scriptedPeerName(request)
	if err != nil {
		return err
	}
	g.mu.Lock()
	step := g.steps[id]
	g.steps[id]++
	if id == g.names[1] {
		for _, message := range request.Messages {
			g.sawReady = g.sawReady || strings.Contains(message.Content, `"status":"ready"`)
			g.sawResult = g.sawResult || strings.Contains(message.Content, "tool=io action=write tool_succeeded") && strings.Contains(message.Content, "shared.txt")
		}
	}
	g.mu.Unlock()
	if step == 1 {
		status := "acquired"
		if id == g.names[1] {
			status = "ready"
		}
		type outcome struct {
			Tool, Action string
			Response     struct{ Status string }
		}
		var loaded, claimed, listed, discussed bool
		for _, msg := range request.Messages {
			if msg.Role != "tool" || msg.ToolName != "codemode" {
				continue
			}
			var body struct {
				Observations []outcome
				Fallback     struct{ Outputs []outcome }
			}
			if err := json.Unmarshal([]byte(msg.Content), &body); err != nil {
				return err
			}
			for _, o := range append(body.Fallback.Outputs, body.Observations...) {
				loaded = loaded || o.Tool == "skill" && o.Action == "load"
				claimed = claimed || o.Tool == "team" && o.Action == "claim" && o.Response.Status == status
				listed = listed || o.Tool == "io" && o.Action == "list"
				discussed = discussed || o.Tool == "team" && o.Action == "discuss"
			}
		}
		found := loaded && claimed && (id == g.names[1] || listed && discussed)
		if !found {
			return fmt.Errorf("missing skill and %s work outcome for %s", status, id)
		}
	}
	wait := func(signal <-chan struct{}) error {
		select {
		case <-signal:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	name, text := "", ""
	var args any
	if id == g.names[0] {
		switch step {
		case 0:
			code := `await Promise.all([tools.skill({action:"load",id:"meca:backend"}), tools.team({action:"claim",summary:"Implement shared.txt", paths:["shared.txt"]}), tools.io({action:"list",path:"."}), tools.team({action:"discuss",message:"I will implement shared.txt."})])`
			body, _ := json.Marshal(map[string]string{"code": code})
			return emit(modelapi.Event{Done: true, Calls: []toolapi.Call{{Name: "codemode", ID: "setup", Arguments: body}}})
		case 1:
			if err := wait(g.waiting); err != nil {
				return err
			}
			name, args = "write_file", map[string]string{"path": "shared.txt", "content": "one implementation\n"}
		case 2:
			name, args = "finish_work", map[string]string{"status": "ready", "summary": "shared.txt is ready"}
		}
	} else {
		switch step {
		case 0:
			if err := wait(g.claimed); err != nil {
				return err
			}
			// A conflict is a value. The same script can register independent
			// work and wait for the owner's actual publication before resuming.
			code := `const {status, value: claim} = await tools.team({action:"claim",summary:"Implement",paths:["shared.txt"]});
            if (status !== "conflict" || !claim.owner) throw Error("no owner");
            return await Promise.all([tools.team({action:"claim",summary:"Verify",paths:["checks.txt"],dependsOn:[claim.sequence]}),
                tools.skill({action:"load",id:"meca:backend"})]);`
			body, _ := json.Marshal(map[string]string{"code": code})
			return emit(modelapi.Event{Done: true, Calls: []toolapi.Call{{Name: "codemode", ID: "claim", Arguments: body}}})
		case 1:
			name, args = "write_file", map[string]string{"path": "checks.txt", "content": "independent checks\n"}
		case 2:
			name, args = "execute_command", map[string]any{"command": "test -s shared.txt"}
		}
	}
	if name == "" {
		return emit(modelapi.Event{Done: true, Delta: "Both files were checked."})
	}
	body, _ := json.Marshal(args)
	return emit(modelapi.Event{Done: true, Delta: text, Calls: modeltest.Calls([]toolapi.Call{{ID: fmt.Sprintf("%s-%d", id, step), Name: name, Arguments: body}})})
}

func TestTeamRecoversFromDuplicateScopeAndSharesActualResult(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	cfg, state, catalog := runtimeFixture(t, home, true)
	store, err := catalog.Create(context.Background(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var names []string
	for range 2 {
		member, err := store.CreateTeamAgent(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, member.ID)
	}
	g := &workTeamModel{names: names, steps: map[string]int{}, claimed: make(chan struct{}), waiting: make(chan struct{})}
	vault := &credentials.Vault{State: state}
	service := testWorkspace(t, home, state, store.Session().ProjectRoot, vault).Team(store, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	writes, conflicts := 0, 0
	result, err := teamrequest.Execute(ctx, service, work.Team, agentrequest.Options{Runtime: agentrequest.Runtime{Config: cfg, Session: store.Session(), Selection: connection.Selection{Model: "fixture"}, Vault: vault}, Text: "Implement shared.txt and independent checks.txt together.", Generator: g}, func(event runrecord.Event) error {
		if event.Agent == names[0] && event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "set_work" {
			close(g.claimed)
		}
		if event.Agent == names[1] && event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "set_work" && strings.Contains(string(event.Output), `"status":"conflict"`) {
			conflicts++
		}
		if event.Agent == names[1] && event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "set_work" && strings.Contains(string(event.Output), `"status":"waiting"`) {
			close(g.waiting)
		}
		if event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "write_file" {
			writes++
		}
		return nil
	})
	if err != nil || result.Status != runrecord.Answered || conflicts != 1 || writes != 2 || !g.sawReady || !g.sawResult {
		t.Fatalf("result=%+v err=%v conflicts=%d writes=%d ready=%t facts=%t", result, err, conflicts, writes, g.sawReady, g.sawResult)
	}
	body, err := os.ReadFile(filepath.Join(project, "shared.txt"))
	if err != nil || string(body) != "one implementation\n" {
		t.Fatal("duplicate implementation overwrote the file", err)
	}
	if len(service.CommandActivity()) != 0 {
		t.Fatal("closed members retained executors")
	}
}
