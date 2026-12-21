//go:build !server

// Purpose: Verify terminal-free invocation, exact session selection and export parsing.
// Pattern: CLI boundary tests.
// Usage: go test ./internal/commands/startup.
// Related: internal/commands/startup/parse.go, cmd/meca/headless.go.
package startup

import (
	"testing"

	"github.com/keonho-kim/meca/internal/agent/work"
)

func TestConversationOptions(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		args           []string
		execution      work.Mode
		print          bool
		format, prompt string
	}{
		{[]string{"--mode", "team"}, work.Team, false, "text", ""},
		{[]string{"-p", "--mode", "single", "review", "this"}, work.Single, true, "text", "review this"},
		{[]string{root, "--mode=swarm", "--format", "json", "Inspect"}, work.Swarm, true, "json", "Inspect"},
	} {
		mode, err := Parse(tc.args, root)
		if err != nil || mode.Execution == nil || *mode.Execution != tc.execution || mode.Print != tc.print || mode.Output != tc.format || mode.Prompt != tc.prompt {
			t.Fatalf("%v: %+v %v", tc.args, mode, err)
		}
	}
}

func TestHeadlessModes(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"--print", "Review"}, {"-p"}, {"--format", "text", "Inspect"}, {"--format", "json", "Inspect"}, {"--session", "session_example", "--export"}, {"--diagnose"}} {
		mode, err := Parse(args, root)
		if err != nil || !mode.Print || mode.Execution != nil {
			t.Fatalf("%v: %+v %v", args, mode, err)
		}
	}
	for _, args := range [][]string{{"--mode", "json"}, {"--format", "xml"}, {"--export"}, {"--diagnose", "unexpected prompt"}, {"--diagnose", "--mode", "team"}, {"--session", "session_example", "--export", "--mode", "single"}} {
		if _, err := Parse(args, root); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
