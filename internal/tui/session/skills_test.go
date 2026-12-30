// Purpose: Verify skill browsing uses workers and previews do not submit model work.
// Pattern: Terminal behavior tests.
// Usage: go test ./internal/tui/session -run TestSkills.
// Related: internal/tui/session/skills.go, internal/tui/session/commands.go.
package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/skills"
)

func writeReviewSkill(t *testing.T, a *app, description string) {
	t.Helper()
	dir := filepath.Join(a.opts.Session.ProjectRoot, ".agents/skills/review")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := "---\nname: review\ndescription: " + description + "\n---\nInstructions"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func receiveSkillResult(t *testing.T, a *app) {
	t.Helper()
	a.workers.Wait()
	select {
	case n := <-a.events:
		a.receive(n)
	default:
		t.Fatal("skill worker did not return a result")
	}
}

func TestSkillsBrowseAndPreview(t *testing.T) {
	a := fixture(t)
	writeReviewSkill(t, a, "Review source")
	page := filepath.Join(a.opts.Session.ProjectRoot, ".agents/skills/review/SKILL.md")
	body, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, append(body, []byte(strings.Repeat("\n\nLong instructions", 50)+"\n\nLast step")...), 0600); err != nil {
		t.Fatal(err)
	}
	command, err := commands.Parse("!skills")
	if err != nil {
		t.Fatal(err)
	}
	a.submitCommand(command)
	receiveSkillResult(t, a)
	if a.page != "skills" || len(a.choices) == 0 || !strings.Contains(a.choices[0], "review") {
		t.Fatal(a.page, a.choices)
	}
	a.choose()
	receiveSkillResult(t, a)
	a.render()
	if a.work.state.active() || a.skills.document == nil || a.skills.document.Name != "review" {
		t.Fatal("preview submitted work or lost selection")
	}
	a.press(tcell.KeyPgDn, tcell.KeyEnd)
	a.render()
	if text := strings.Join(screenRows(a, 24), " "); !strings.Contains(text, "Last step") {
		t.Fatal("end of skill preview was unreachable")
	}
	a.press(tcell.KeyPgUp, tcell.KeyHome)
	a.render()
	if a.previewOffset != 0 {
		t.Fatal("could not return to the start of the skill")
	}
	a.press(tcell.KeyEscape)
	if a.skills.document != nil || a.page != "skills" || len(a.choices) == 0 || !strings.Contains(a.choices[a.choice], "review") {
		t.Fatal("Esc did not restore skill list")
	}
}

func TestSkillsCompletionPreservesDraftWithoutSubmission(t *testing.T) {
	a := fixture(t)
	writeReviewSkill(t, a, "Review source")
	typeInput(a, "Use $rev")
	for a.skills.hintBusy {
		receiveSkillResult(t, a)
	}
	if len(a.compose.commandHints) != 1 || a.compose.commandHints[0].Name != "$review" {
		t.Fatal(a.compose.commandHints)
	}
	a.press(tcell.KeyEnter)
	if a.compose.editor.String() != "Use $review " || a.work.state.active() {
		t.Fatal("completion submitted or replaced the draft")
	}
}

func TestSkillsCommandWaitsForOutstandingCompletion(t *testing.T) {
	a := fixture(t)
	typeInput(a, "$r")
	a.submitCommand(commands.Command{Kind: commands.Skills})
	for a.skills.busy {
		receiveSkillResult(t, a)
	}
	if a.page != "skills" {
		t.Fatal("!skills was dropped behind autocomplete")
	}
}

func TestSkillsCompletionRefreshesSameQuery(t *testing.T) {
	a := fixture(t)
	clock := time.Unix(1000, 0)
	a.opts.Skills = skills.New(a.opts.Session.ProjectRoot, t.TempDir(), skills.Options{Redact: func(v string) string { return v }, Check: func(string) error { return nil }, Now: func() time.Time { return clock }})
	complete := func() {
		t.Helper()
		a.requestMentionHints("$rev")
		receiveSkillResult(t, a)
	}
	a.compose.editor.Set("$rev")
	writeReviewSkill(t, a, "Old description")
	complete()
	writeReviewSkill(t, a, "Current description")
	clock = clock.Add(2 * time.Second)
	complete()
	if len(a.compose.commandHints) != 1 || !strings.Contains(a.compose.commandHints[0].Description, "Current description") {
		t.Fatal("same query retained stale metadata", a.compose.commandHints)
	}
}
