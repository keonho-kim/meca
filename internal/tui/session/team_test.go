// Purpose: Verify execution mode controls, independent team streams and Swarm settings.
// Pattern: Virtual terminal behavior tests.
// Usage: go test ./internal/tui/session -run 'Team|Swarm|ModeSelection'.
// Related: internal/tui/session/team_events.go, internal/tui/session/team_state.go.
package session

import (
	"context"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func TestTeamStreamsStayInTheirOwnMessageBlocks(t *testing.T) {
	a := screenFixture(t)
	a.team.mode = work.Team
	a.team.begin()
	for _, event := range []runrecord.Event{
		{Kind: "generation_started", Agent: "Hana"},
		{Kind: "stream", Agent: "Hana", Text: "first", Thinking: "hidden reasoning"},
		{Kind: "generation_started", Agent: "Ren"},
		{Kind: "stream", Agent: "Ren", Text: "second"},
		{Kind: "stream", Agent: "Hana", Text: "first complete"},
		{Kind: "team_progress", Agent: "Ren", Text: "second"},
		{Kind: "team_progress", Agent: "Hana", Text: "first complete"},
		{Kind: "team_message", Agent: "Ren", Text: "Please keep the interface."},
	} {
		a.receiveRuntime(&event)
	}
	var text strings.Builder
	for _, block := range a.chat.output.Blocks {
		text.WriteString(block.Text)
	}
	value := text.String()
	if strings.Count(value, "first complete") != 1 || strings.Count(value, "second") != 1 || strings.Contains(value, "hidden reasoning") {
		t.Fatalf("mixed output: %s", value)
	}
	if !strings.Contains(value, "Ren") {
		t.Fatal("public sender missing")
	}
	if strings.Contains(value, "#team") {
		t.Fatal("unnecessary broadcast recipient")
	}
	a.render()
}

func TestModeSelectionPersistsWithoutStartingWork(t *testing.T) {
	a := fixture(t)
	a.opts.Team = &teamrequest.Service{}
	typeInput(a, "!mode")
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if a.configPanel == nil {
		t.Fatal("expected mode picker")
	}
	key := func(k tcell.Key) { a.keyEvent(tcell.NewEventKey(k, "", 0)) }
	for _, width := range []int{80, 18, 12} {
		a.screen.SetSize(width, 18)
		a.render()
		rows := screenRows(a, 12)
		for _, label := range []string{"Single", "Team", "Swarm"} {
			if !strings.Contains(strings.Join(rows, "\n"), label) {
				t.Fatalf("missing %s: %q", label, rows)
			}
		}
	}
	key(tcell.KeyDown)
	key(tcell.KeyEnter)
	selected, err := a.opts.Store.ExecutionMode(a.ctx)
	if err != nil || selected != work.Team || a.team.mode != work.Team || a.work.state.active() {
		t.Fatal(selected, err)
	}
	a.screen.SetSize(80, 18)
	a.showConfig()
	a.render()
	if text := strings.Join(screenRows(a, 18), "\n"); strings.Contains(text, "Single") || !strings.Contains(text, a.language.Text("Tokens")) {
		t.Fatal(text)
	}
	a.configKey(tcell.KeyUp)
	a.configKey(tcell.KeyEnter)
	if mode, err := a.opts.Store.ExecutionMode(a.ctx); err != nil || mode != work.Team {
		t.Fatal(mode, err)
	}
}

func TestTeamCancellationFinishesEveryStream(t *testing.T) {
	a := screenFixture(t)
	a.team.mode = work.Team
	for range 3 {
		a.team.begin()
		for _, id := range []string{"Hana", "Ren"} {
			a.receiveTeam(&runrecord.Event{Kind: "generation_started", Agent: id})
			a.receiveTeam(&runrecord.Event{Kind: "stream", Agent: id, Text: "**unfinished** contribution"})
		}
		a.render()
		a.team.finish(&a.chat.output)
		for _, block := range a.chat.output.Blocks {
			if block.Streaming {
				t.Fatal("cancelled stream remained active in later requests")
			}
		}
	}
}

func TestTeamFooterShowsActiveNamesInJoinOrder(t *testing.T) {
	for _, language := range []locale.Language{locale.Korean, locale.English} {
		a := screenFixture(t)
		a.language = language
		a.team.mode = work.Team
		a.team.begin()
		a.connection.selection.Model = "test-model"
		label := "Team"
		if language == locale.Korean {
			label = "팀"
		}
		if caption := a.teamCaption(); caption != label {
			t.Fatalf("empty team caption: %q", caption)
		}
		for _, step := range []struct{ name, event, names string }{
			{"Ren", "joined", "Ren"},
			{"Hana", "joined", "Ren Hana"},
			{"Ren", "joined", "Ren Hana"},
			{"Ren", "left", "Hana"},
			{"Ren", "left", "Hana"},
			{"Ren", "joined", "Hana Ren"},
		} {
			a.receiveRuntime(&runrecord.Event{Kind: "team_notice", Agent: step.name, Text: step.event})
			want := "test-model · " + label + " " + step.names
			if got := a.footerModel(); got != want {
				t.Fatalf("%s %s: footer %q, want %q", step.name, step.event, got, want)
			}
			a.render()
			_, height := a.screen.Size()
			if shown := screenLine(a.screen, height-a.footerRows, 80); !strings.Contains(shown, want) {
				t.Fatalf("footer did not render active names: %q", shown)
			}
		}
		// A delayed runtime event must not make a departed peer active again.
		a.receiveRuntime(&runrecord.Event{Kind: "generation_started", Agent: "Arjun"})
		if a.teamCaption() != label+" Hana Ren" {
			t.Fatal("unjoined peer appeared in the footer")
		}
		a.team.mode = work.Single
		if a.teamCaption() != label+" Hana Ren" {
			t.Fatal("deferred mode change hid the active request")
		}
		a.team.finish(&a.chat.output)
		if a.teamCaption() != "" {
			t.Fatal("finished team retained active names")
		}
		a.team.mode = work.Team
		if a.teamCaption() != label {
			t.Fatal("completed request retained previous peer names")
		}
	}
}

func TestSwarmChatKeepsDraftAndModeDuringAssignments(t *testing.T) {
	a := fixture(t)
	a.language = locale.English
	a.opts.Team = &teamrequest.Service{Spawn: func(context.Context, work.Task) (teamrequest.Worker, error) {
		t.Fatal("opening Swarm launched a child without work")
		return teamrequest.Worker{}, nil
	}}
	choose := func(k tcell.Key) {
		a.submitCommand(commands.Command{Kind: commands.Mode})
		a.configKey(k)
		a.configKey(tcell.KeyEnter)
	}
	shown := func() string {
		a.render()
		_, height := a.screen.Size()
		return strings.Join(screenRows(a, height), "\n")
	}
	choose(tcell.KeyUp)
	if text := shown(); !strings.Contains(text, "SWARM") || !strings.Contains(text, "Ready") {
		t.Fatal(text)
	}
	a.work.state = workerAgent
	a.team.hud = view.NewSwarmHUD([]work.Assignment{
		{Status: "running", Mode: "single", Time: "09:01:02", Title: "Inspect API", Phase: "tool", Tool: "read_file", Progress: "Checking routes"},
		{Status: "queued", Mode: "team", Time: "09:01:02", Title: "Review tests"},
	})
	a.compose.editor.Set("follow-up")
	for _, width := range []int{80, 38} {
		a.screen.SetSize(width, 18)
		text := shown()
		if !strings.Contains(text, "Inspect API") || !strings.Contains(text, "Review tests") || !strings.Contains(text, "follow-up") || strings.Contains(text, "read_file") || !strings.Contains(text, "Running") || !strings.Contains(text, "Checking routes") {
			t.Fatal(text)
		}
	}
	key := func(k tcell.Key) { a.keyEvent(tcell.NewEventKey(k, "", 0)) }
	a.screen.SetSize(88, 34)
	if text := shown(); !strings.Contains(text, "Activity") || !strings.Contains(text, "follow-up") {
		t.Fatal(text)
	}
	key(tcell.KeyF2)
	if text := shown(); strings.Contains(text, "Inspect API") || !strings.Contains(text, "follow-up") || a.team.mode != work.Swarm || !a.work.state.active() {
		t.Fatal(text)
	}
	key(tcell.KeyF3)
	if labels := keymapLabels(t, a); labels["Tab"] != "Assignments" || labels["Enter"] != "Open" || labels["F1"] != "" {
		t.Fatal(labels)
	}
	if text := shown(); !strings.Contains(text, "Activity") || !strings.Contains(text, "Review tests") {
		t.Fatal(text)
	}
	key(tcell.KeyUp)
	key(tcell.KeyEscape)
	if a.team.hud.BoardFocused() || a.compose.editor.String() != "follow-up" || !a.work.state.active() {
		t.Fatal("board changed running request or draft")
	}
	choose(tcell.KeyDown)
	if a.team.mode != work.Swarm {
		t.Fatal("mode changed during a task")
	}
	a.work.state = workerIdle
	choose(tcell.KeyDown)
	if text := shown(); strings.Contains(text, "SWARM") || strings.Contains(text, "Inspect API") {
		t.Fatal(text)
	}
}

func TestSwarmLimitInModePicker(t *testing.T) {
	a := fixture(t)
	key := func(k tcell.Key) { a.keyEvent(tcell.NewEventKey(k, "", 0)) }
	open := func() { a.submitCommand(commands.Command{Kind: commands.Mode}) }
	open()
	key(tcell.KeyRight)
	if a.configPanel.value != config.DefaultSwarmConcurrency {
		t.Fatal("disabled Swarm accepted edits")
	}
	key(tcell.KeyEscape)
	a.team.mode = work.Swarm
	open()
	key(tcell.KeyRight)
	for range 10 {
		key(tcell.KeyDown)
	}
	key(tcell.KeyEscape)
	if a.opts.Config.SwarmConcurrency != config.DefaultSwarmConcurrency {
		t.Fatal("cancel committed the draft")
	}
	open()
	key(tcell.KeyTab)
	for range 18 {
		key(tcell.KeyUp)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "2", 0))
	a.render()
	if !strings.Contains(strings.Join(screenRows(a, 18), "\n"), "↕ 16") {
		t.Fatal("missing staged concurrency")
	}
	key(tcell.KeyEnter)
	a.receive(<-a.events)
	saved, err := config.Load(a.opts.State)
	if err != nil || saved.SwarmConcurrency != 16 || a.opts.Config.SwarmConcurrency != 16 || a.configPanel != nil {
		t.Fatal(saved.SwarmConcurrency, err)
	}
}
