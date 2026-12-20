// Purpose: Verify request-local discovery and durable explicit skill reads.
// Pattern: Request behavior tests with local fixtures.
// Usage: go test ./internal/agent/run -run TestSkill.
// Related: internal/agent/run/skills.go, internal/agent/run/conversation.go.
package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/skills"
)

func skillRunner(t *testing.T, j *journal) (Runner, *generator) {
	t.Helper()
	project := t.TempDir()
	dir := filepath.Join(project, ".agents", "skills", "review")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: review\ndescription: Review source\ndisable-model-invocation: true\n---\nRead-me-exactly"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{"Done"}}
	r := fixture(g, &executor{}, j)
	r.Skills = skills.New(project, t.TempDir(), skills.Options{Redact: r.Redact, Check: func(string) error { return nil }})
	return r, g
}

func TestSkillMentionReadBeforeFirstModelRequest(t *testing.T) {
	j := &journal{}
	r, g := skillRunner(t, j)
	var reads int
	_, err := r.Run(context.Background(), "Use #review", func(e runrecord.Event) error {
		if e.Skill != nil {
			reads++
			if len(j.events) == 0 || j.events[len(j.events)-1].Kind != "skill_loaded" || !strings.Contains(string(j.events[len(j.events)-1].Output), "Read-me-exactly") || len(e.Output) != 0 {
				t.Fatal("read published before commit")
			}
		}
		return nil
	})
	if err != nil || reads != 1 {
		t.Fatalf("reads=%d err=%v", reads, err)
	}
	text := ""
	for _, m := range g.requests[0].Messages {
		text += m.Content
	}
	if strings.Count(text, "Read-me-exactly") != 1 {
		t.Fatalf("request=%s", text)
	}
}

func TestSkillFailedCommitDoesNotPublishRead(t *testing.T) {
	j := &journal{failKind: "skill_loaded"}
	r, g := skillRunner(t, j)
	reads := 0
	_, err := r.Run(context.Background(), "#review", func(e runrecord.Event) error {
		if e.Skill != nil {
			reads++
		}
		return nil
	})
	if err == nil || reads != 0 || len(g.requests) != 0 {
		t.Fatalf("reads=%d requests=%d err=%v", reads, len(g.requests), err)
	}
}

func TestSkillCatalogStaysOutOfHistoryAndRefreshesBetweenRequests(t *testing.T) {
	tools, project, _ := skillDeliveryTools(t)
	j := &journal{}
	g := &generator{replies: []string{codeCall("return 7"), "done", "done"}}
	r := fixture(g, &executor{}, j)
	r.Tools, r.Skills, r.DiscoverSkills = tools, tools.Skills(), tools.Skills().ModelCatalog
	dir := filepath.Join(project, ".agents", "skills", "format")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, description := range []string{"initial guidance", "new guidance"} {
		doc := "---\nname: format\ndescription: " + description + "\n---\nprivate-body-marker"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
		start := len(g.requests)
		if _, err := r.Run(t.Context(), "Inspect", emit); err != nil {
			t.Fatal(err)
		}
		for _, req := range g.requests[start:] {
			copies := 0
			for _, m := range req.Messages {
				if strings.Contains(m.Content, "private-body-marker") {
					t.Fatal("body was loaded implicitly")
				}
				if strings.Contains(m.Content, "project:format") {
					if m.Role == "system" || !strings.Contains(m.Content, description) {
						t.Fatal("misplaced or stale metadata", m.Content)
					}
					copies++
				}
			}
			if copies != 1 {
				t.Fatal("expected one preview per decision", copies)
			}
		}
	}
	for _, m := range j.messages {
		if strings.Contains(m.Content, "project:format") {
			t.Fatal("catalog persisted in conversation")
		}
	}
}
