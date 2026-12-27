// Purpose: Verify the main agent receives the applicable system and project instructions.
// Pattern: Runtime prompt contract tests.
// Usage: go test ./internal/agent/run -run TestMainAgentPrompt.
// Related: internal/agent/run/run.go, internal/agent/prompt/defaults.go.
package run

import (
	"strconv"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

func TestMainAgentPrompt(t *testing.T) {
	g := &generator{replies: []string{"Hello"}}
	r := fixture(g, &executor{}, &journal{})
	templates := prompt.Defaults()
	templates.System = "COMMON_RULE"
	r.Prompts, r.ProjectInstructions = &templates, "PROJECT_RULE"
	r.ProjectRoot = "/projects/selected directory"
	if _, err := r.Run(t.Context(), "hello", emit); err != nil {
		t.Fatal(err)
	}
	request := g.requests[0]
	if !strings.Contains(request.Messages[0].Content, strconv.Quote(r.ProjectRoot)) {
		t.Fatal("model was not told its actual project directory")
	}
	for _, rule := range []string{"COMMON_RULE", "PROJECT_RULE"} {
		if strings.Count(request.Messages[0].Content, rule) != 1 {
			t.Fatalf("missing or repeated %s", rule)
		}
	}
	last := request.Messages[len(request.Messages)-1].Content
	if last != "hello" {
		t.Fatal("current work context was lost")
	}
}

func TestProjectDirectorySurvivesCompaction(t *testing.T) {
	s := execution{runner: Runner{ProjectRoot: "/projects/new\nquoted\"path", Redact: func(s string) string { return s }}, limits: DefaultLimits(), checkpoint: runrecord.Checkpoint{Objective: "Continue here"}, context: contextState{system: "rules", memoryContext: "Earlier work used /projects/old"}}
	request, err := s.request(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request.Messages[0].Content, strconv.Quote(s.runner.ProjectRoot)) {
		t.Fatal("compacted history lost or corrupted the active project directory")
	}
}
