// Purpose: Verify native team collaboration against real isolated stores and local file tools.
// Pattern: Scripted model integration test.
// Usage: go test -race ./cmd/meca -run TestTeamSessions.
// Related: cmd/meca/team.go, internal/commands/teamrequest/request.go.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config/credentials"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	teamcatalog "github.com/keonho-kim/meca/internal/tools/team/catalog"
)

type teamModel struct {
	appTool       string
	mu            sync.Mutex
	steps         map[string]int
	names         []string
	invitations   int
	expectedSkill string
	restore       bool
	sawPeer       bool
}

// The model receives its identity in the system message, including for new invitees.
func scriptedPeerName(request modelapi.Request) (string, error) {
	if len(request.Messages) > 0 {
		_, tail, found := strings.Cut(request.Messages[0].Content, "Your name here is ")
		name, _, end := strings.Cut(tail, ".")
		if found && end && name != "" {
			return name, nil
		}
	}
	return "", fmt.Errorf("missing peer identity")
}

func workSummary(name string) string {
	return name + " is creating a separate contribution file."
}

func (g *teamModel) Generate(ctx context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	if g.expectedSkill != "" {
		found := false
		for _, message := range request.Messages {
			if message.Role == "user" && strings.Contains(message.Content, g.expectedSkill) {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("missing current project skill %q", g.expectedSkill)
		}
	}
	id, err := scriptedPeerName(request)
	if err != nil {
		return err
	}
	g.mu.Lock()
	if !slices.Contains(g.names, id) {
		g.names = append(g.names, id)
	}
	for _, m := range request.Messages {
		if m.Role != "user" || g.sawPeer {
			continue
		}
		for _, peer := range g.names {
			if peer != id && strings.Contains(m.Content, workSummary(peer)) {
				g.sawPeer = true
				break
			}
		}
	}
	step := g.steps[id]
	g.steps[id]++
	restore := g.restore
	names := append([]string(nil), g.names...)
	g.mu.Unlock()
	var name string
	var arguments any
	var calls []toolapi.Call
	retryDeparture := false
	for i := len(request.Messages) - 1; i >= 0; i-- {
		m := request.Messages[i]
		if m.Role != "tool" {
			continue
		}
		if m.ToolName == "codemode" {
			var result struct {
				LastToolFailure *struct {
					Tool  string `json:"tool"`
					Value struct {
						Failure *faults.Failure `json:"failure"`
					} `json:"response"`
				} `json:"last_tool_failure"`
			}
			if json.Unmarshal([]byte(m.Content), &result) == nil && result.LastToolFailure != nil && result.LastToolFailure.Tool == "team" && result.LastToolFailure.Value.Failure != nil && result.LastToolFailure.Value.Failure.Code == "team_feedback_pending" {
				retryDeparture = true
			}
		}
		break
	}
	if retryDeparture {
		name = "leave_team"
		arguments = map[string]string{"message": id + " reviewed the current teammate results and finished its contribution."}
	} else {
		switch step {
		case 0:
			if id == names[0] {
				for i := range max(1, g.invitations) {
					invitation := map[string]string{"domain": fmt.Sprintf("independent-file-%d", i), "message": "Create your own name.txt as an independent contribution. Claim the file before writing. Preserve the other teammates files and report results publicly."}
					if restore {
						invitation["member_name"] = names[i+2]
					}
					body, _ := json.Marshal(invitation)
					calls = append(calls, toolapi.Call{ID: fmt.Sprintf("%s-invite-%d", id, i), Name: "add_team_member", Arguments: body})
				}
			} else {
				name = "list_team_members"
				arguments = map[string]string{}
			}
		case 1:
			name = "set_work"
			arguments = map[string]any{"summary": workSummary(id), "paths": []string{id + ".txt"}}
		case 2:
			name = "write_file"
			arguments = map[string]string{"path": id + ".txt", "content": "A verified local contribution\n"}
			if id == names[1] {
				name = "execute_command"
				arguments = map[string]string{"command": "printf 'A verified local contribution\\n' > " + id + ".txt"}
			}
			if g.appTool != "" {
				name = g.appTool
			}
		case 3:
			name = "leave_team"
			arguments = map[string]string{"message": id + " created its file. No integration test was requested."}
		default:
			if err := emit(modelapi.Event{Streaming: true, Delta: "The requested contributions are written."}); err != nil {
				return err
			}
			return emit(modelapi.Event{Done: true, Usage: &modelapi.TokenUsage{Input: 11, Output: 7}})
		}
	}
	if len(calls) == 0 {
		body, _ := json.Marshal(arguments)
		calls = []toolapi.Call{{ID: fmt.Sprintf("%s-%d", id, step), Name: name, Arguments: body}}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return emit(modelapi.Event{Done: true, Delta: "I will update " + id + ".txt with my independent contribution.", Calls: modeltest.Calls(calls), Usage: &modelapi.TokenUsage{Input: 11, Output: 7}})
}

func TestTeamSessionsExecuteAndRestoreWithPrivateDatabases(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	configuration, state, catalog := runtimeFixture(t, home, false)
	store, err := catalog.Create(context.Background(), project, project)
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
	for _, definition := range local.Definitions() {
		if teamcatalog.IsTool(definition.Name) {
			t.Fatalf("team tool leaked into the single executor: %s", definition.Name)
		}
	}
	if err := local.Close(); err != nil {
		t.Fatal(err)
	}
	var original []string
	const expandedTeamSize = 9
	for range 2 {
		if _, err := store.CreateTeamAgent(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(project, ".agents", "skills", "review")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for round := range 2 {
		description := fmt.Sprintf("Review criteria for round %d", round)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: review\ndescription: "+description+"\n---\nReview the request."), 0600); err != nil {
			t.Fatal(err)
		}
		seeded, err := store.TeamMembers(context.Background(), "", expandedTeamSize)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, member := range seeded {
			names = append(names, member.ID)
		}
		model := &teamModel{expectedSkill: description, steps: map[string]int{}, names: names, invitations: expandedTeamSize - 2, restore: round > 0}
		var events []runrecord.Event
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		result, err := service.Run(ctx, agentrequest.Options{Runtime: agentrequest.Runtime{Config: configuration, Session: store.Session(), Selection: connection.Selection{Model: "test-model"}, Vault: vault}, Text: "Create independent contributions inside the project.", Generator: model}, func(event runrecord.Event) error { events = append(events, event); return nil })
		cancel()
		if err != nil || result.Status != runrecord.Answered || result.Text == "" {
			t.Fatalf("round %d result=%+v error=%v", round, result, err)
		}
		sawShellTargets := false
		deferredDepartures := map[string]bool{}
		for _, event := range events {
			sawShellTargets = sawShellTargets || event.Kind == "team_observation" && strings.Contains(event.Text, "May have affected:")
			if event.Kind == "tool_failed" || event.Kind == "tool_interrupted" {
				if event.Call != nil && event.Call.Name == "codemode" {
					var result struct {
						LastToolFailure *struct {
							Tool  string `json:"tool"`
							Value struct {
								Failure *faults.Failure `json:"failure"`
							} `json:"response"`
						} `json:"last_tool_failure"`
					}
					if json.Unmarshal(event.Output, &result) == nil && result.LastToolFailure != nil && result.LastToolFailure.Tool == "team" && result.LastToolFailure.Value.Failure != nil && result.LastToolFailure.Value.Failure.Code == "team_feedback_pending" {
						continue
					}
				}
				if op := event.Operation; event.Kind == "tool_interrupted" && event.Call != nil && event.Call.Name == "leave_team" && op != nil && op.Failure != nil && op.Failure.Code == "team_feedback_pending" {
					deferredDepartures[event.Agent] = true
					continue
				}
				t.Fatalf("scripted happy path failed a tool: %+v", event)
			}
			if event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "leave_team" {
				delete(deferredDepartures, event.Agent)
			}
		}
		if len(deferredDepartures) > 0 {
			t.Fatal("deferred departure never reviewed the feedback", deferredDepartures)
		}
		if !sawShellTargets {
			t.Fatal("known shell mutation targets were not shared as uncertain effects")
		}
		members, err := store.TeamMembers(context.Background(), "", 100)
		if err != nil || len(members) != expandedTeamSize {
			t.Fatalf("members=%+v err=%v", members, err)
		}
		if round == 0 {
			for _, m := range members {
				original = append(original, m.Session)
			}
		} else {
			for i, m := range members {
				if original[i] != m.Session {
					t.Fatal("restored a different private session")
				}
			}
		}
		if !model.sawPeer {
			t.Fatal("public speech never reached private contexts")
		}
		for _, member := range members {
			body, err := os.ReadFile(filepath.Join(project, member.ID+".txt"))
			if err != nil || string(body) != "A verified local contribution\n" {
				t.Fatalf("file %s: %q %v", member.ID, body, err)
			}
			private, err := store.OpenTeamAgent(context.Background(), member.Session)
			if err != nil {
				t.Fatal(err)
			}
			cursor, err := private.ContextCursor(context.Background(), private.Session().ID)
			if closeErr := private.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil || cursor == 0 {
				t.Fatalf("missing durable receive cursor: %d %v", cursor, err)
			}
		}
		if len(service.CommandActivity()) != 0 {
			t.Fatal("executor retained after team completion")
		}
	}
	ctx := context.Background()
	records, _, err := store.Timeline(ctx, store.Session().ID, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	resolved := false
	for _, record := range records {
		resolved = resolved || record.Event.Agent != "" && record.Event.Call != nil && record.Event.Call.Name == "write_file"
	}
	if !resolved {
		t.Fatal("private tool references did not restore")
	}
	var exported strings.Builder
	if err := store.Export(ctx, store.Session().ID, &exported); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(exported.String(), `"kind":"team_reference"`) {
		t.Fatal("export did not hydrate original referenced events")
	}
	conversations, err := catalog.Conversations(ctx, project)
	if err != nil || len(conversations) != 1 {
		t.Fatalf("private sessions leaked into conversation picker: %d %v", len(conversations), err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := catalog.Open(ctx, project, conversations[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	members, err := reopened.TeamMembers(ctx, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range members {
		private, err := reopened.OpenTeamAgent(ctx, member.Session)
		if err != nil {
			t.Fatal(err)
		}
		messages, err := private.ContextMessages(ctx, private.Session().ID, 0, 1<<20, false, nil)
		closeErr := private.Close()
		if err != nil || closeErr != nil || len(messages) == 0 {
			t.Fatalf("private context did not survive reopening: %v %v", err, closeErr)
		}
	}
}
