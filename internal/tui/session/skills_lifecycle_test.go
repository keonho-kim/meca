// Purpose: Verify skill previews, hints and expired listing cursors.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tui/session.
// Related: internal/tui/session/skills.go, internal/tui/session/menu_keys.go, internal/skills/snapshot.go.
package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func TestSkillPreviewLifecycle(t *testing.T) {
	a := screenFixture(t)
	doc := &instruction.Document{Metadata: instruction.Metadata{Name: "review"}, Body: strings.Repeat("line\n", 100)}
	layout, err := view.BuildPreview(t.Context(), doc.Body, 80, false)
	if err != nil {
		t.Fatal(err)
	}
	a.page = "skills"
	a.skills.document, a.skills.preview = doc, layout
	a.previewOffset = 8
	a.receiveSkills(&skillNotice{document: doc, preview: layout, width: 80, layoutOnly: true})
	if a.previewOffset != 8 {
		t.Fatal("layout reset the current scroll")
	}
	a.menuInput.Set(":q")
	a.menuKey(tcell.NewEventKey(tcell.KeyEnter, "", 0))
	if a.skills.document != nil || a.skills.preview != nil || a.page != "chat" {
		t.Fatal("skill exit retained its document")
	}
	a.receiveSkills(&skillNotice{document: doc, preview: layout, width: 80})
	if a.skills.document != nil {
		t.Fatal("late result restored a closed preview")
	}
}

func TestSkillHintCannotReopenAfterCursorMoves(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("$rev")
	a.compose.editor.Cursor = 1
	a.skills.hintBusy = true
	a.receiveSkills(&skillNotice{query: "$rev", suggestions: []instruction.Metadata{{Name: "review"}}})
	if a.skills.hintBusy || a.compose.commandOpen || len(a.compose.commandHints) != 0 {
		t.Fatal("late completion reopened hints away from the insertion boundary")
	}
}

func TestSkillsExpiredCursorRestartsFromCurrentCatalog(t *testing.T) {
	a := screenFixture(t)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a.opts.Skills = skills.New(a.opts.Session.ProjectRoot, a.opts.Home, skills.Options{Now: func() time.Time { return now }, Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	for _, name := range []string{"first", "second"} {
		dir := filepath.Join(a.opts.Session.ProjectRoot, ".agents", "skills", name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: Browse source\n---\nInstructions"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	page, err := a.opts.Skills.List(t.Context(), "", 1)
	if err != nil || page.NextCursor == "" {
		t.Fatal(page, err)
	}
	now = now.Add(3 * time.Minute)
	a.page = "skills"
	a.loadSkillPage(page.NextCursor)
	a.workers.Wait()
	select {
	case n := <-a.events:
		a.receive(n)
	default:
		t.Fatal("missing restarted listing")
	}
	if a.skills.busy || len(a.skills.page.Items) != 2 || a.skills.page.Items[0].Name != "first" {
		t.Fatal("expired cursor left a failed menu", a.status, a.choices)
	}
}
