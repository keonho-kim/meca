// Purpose: Check immediate inspection, output ownership and public coordination across peers.
// Pattern: Scripted model integration test with real private stores and local tools.
// Usage: go test ./cmd/meca -run TestTeamInspectsAndCoordinatesWork.
// Related: internal/commands/teamrequest/peer.go, internal/tools/team/admission.go.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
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
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type communicatingTeamModel struct {
	names         []string
	mu            sync.Mutex
	steps         map[string]int
	bDiscussed    chan struct{}
	sawInspection bool
	sawPeer       bool
	sawDiscussion bool
	sawNotice     bool
}

func (g *communicatingTeamModel) Generate(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	id, err := scriptedPeerName(request)
	if err != nil {
		return err
	}
	g.mu.Lock()
	step := g.steps[id]
	g.steps[id]++
	if id == g.names[0] && step == 1 {
		for _, message := range request.Messages {
			g.sawInspection = g.sawInspection || message.Role == "tool" && strings.Contains(message.Content, "inspection-ready")
			g.sawPeer = g.sawPeer || message.Role == "user" && strings.Contains(message.Content, g.names[1]) && strings.Contains(message.Content, "I will implement b.txt")
			if strings.Contains(message.Content, "The locked-account response is 423.") {
				g.mu.Unlock()
				return fmt.Errorf("message reached a peer before it was opened")
			}
			g.sawNotice = g.sawNotice || strings.Contains(message.Content, "unread")
		}
	}
	if id == g.names[0] && step == 2 {
		for _, m := range request.Messages {
			if m.Role == "tool" && strings.Contains(m.Content, "The locked-account response is 423.") {
				g.sawDiscussion = true
			}
		}
	}
	g.mu.Unlock()
	if id == g.names[0] && step == 0 {
		select {
		case <-g.bDiscussed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	var name, text string
	var args any
	switch {
	case id == g.names[0] && step == 0:
		name, args = "execute_command", map[string]string{"command": "printf inspection-ready"}
	case id == g.names[0] && step == 1:
		name, args = "read_team_messages", map[string]any{}
	case id == g.names[0] && step == 2:
		name, args = "execute_command", map[string]string{"command": "printf unclaimed > silent.txt"}
	case id == g.names[0] && step == 3:
		name, args = "set_work", map[string]any{"summary": "Implement a.txt alongside " + g.names[1], "paths": []string{"a.txt"}}
		text = g.names[1] + " is implementing b.txt; I will implement a.txt and keep b.txt unchanged."
	case id == g.names[1] && step == 0:
		name, args = "set_work", map[string]any{"summary": "Implement b.txt", "paths": []string{"b.txt"}}
		text = "I will implement b.txt. " + g.names[0] + " can handle a.txt independently."
	case id == g.names[0] && step == 4:
		name, args = "write_file", map[string]string{"path": "a.txt", "content": "A contribution\n"}
	case id == g.names[1] && step == 1:
		name, args = "discuss", map[string]any{"message": "The locked-account response is 423.", "mentions": []string{g.names[0]}}
	case id == g.names[1] && step == 2:
		name, args = "write_file", map[string]string{"path": "b.txt", "content": "B contribution\n"}
	default:
		return emit(modelapi.Event{Delta: "The contributions are complete.", Done: true})
	}
	body, _ := json.Marshal(args)
	return emit(modelapi.Event{Delta: text, Calls: modeltest.Calls([]toolapi.Call{{ID: fmt.Sprintf("%s-%d", id, step), Name: name, Arguments: body}}), Done: true})
}

func TestTeamInspectsAndCoordinatesWork(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	configuration, state, catalog := runtimeFixture(t, home, false)
	store, err := catalog.Create(context.Background(), project, project)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	vault := &credentials.Vault{State: state}
	service := (workspaceTools{home: home, state: state, vault: vault}).team(store, nil)
	var names []string
	for range 2 {
		member, err := store.CreateTeamAgent(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, member.ID)
	}
	model := &communicatingTeamModel{steps: map[string]int{}, names: names, bDiscussed: make(chan struct{})}
	unclaimedRejected := false
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := teamrequest.Execute(ctx, service, work.Team, agentrequest.Options{Runtime: agentrequest.Runtime{Config: configuration, Session: store.Session(), Selection: connection.Selection{Model: "test-model"}, Vault: vault}, Text: "Create a.txt and b.txt together; coordinate separate contributions.", Generator: model}, func(event runrecord.Event) error {
		if event.Kind == "tool_interrupted" && event.ErrorCode == "team_work_conflict" {
			unclaimedRejected = true
		}
		if event.Kind == "team_discussion" && event.Agent == names[1] {
			close(model.bDiscussed)
		}
		return nil
	})
	if err != nil || result.Status != runrecord.Answered {
		t.Fatalf("team result=%+v error=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(project, "silent.txt")); !os.IsNotExist(err) || !unclaimedRejected {
		t.Fatalf("unclaimed output was not rejected: %v", err)
	}
	if !model.sawInspection || !model.sawPeer || !model.sawNotice || !model.sawDiscussion {
		t.Fatalf("inspection=%t peer=%t notified=%t discussion=%t", model.sawInspection, model.sawPeer, model.sawNotice, model.sawDiscussion)
	}
	for _, file := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(project, file)); err != nil {
			t.Fatal(err)
		}
	}
}
