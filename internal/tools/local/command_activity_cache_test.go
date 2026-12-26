// Purpose: Verify active commands reflect new credential masking rules.
// Pattern: Metadata-only cache invalidation regression.
// Usage: go test ./internal/tools/local.
// Related: internal/tools/local/commands.go, internal/tools/local/command_live.go.
package local

import (
	"os"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/tools/local/process"
)

func TestCommandActivityMaskTracksVaultRevision(t *testing.T) {
	e, _ := testExecutor(t)
	e.BeginCommands(t.Context())
	defer e.StopCommands()
	id, err := e.commands.Start(t.Context(), process.Command{Directory: e.project, Text: "sleep 60 # private", Env: os.Environ()}, process.CallIdentity{CallID: "call"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	version := 0
	e.redactionVersion = func() int { return version }
	e.redact = func(text string) string {

		if version > 0 {
			return strings.ReplaceAll(text, "private", "[redacted]")
		}
		return text
	}
	if runs := e.CommandActivity(); len(runs) != 1 || !strings.Contains(runs[0].Command, "private") {
		t.Fatal("missing running command", runs)
	}
	version++
	if runs := e.CommandActivity(); len(runs) != 1 || strings.Contains(runs[0].Command, "private") || !strings.Contains(runs[0].Command, "[redacted]") {
		t.Fatal("vault revision reused an unsafe label", runs)
	}
	e.StopCommands()
	if err := e.AcknowledgeCommand(id); err != nil {
		t.Fatal(err)
	}
	if len(e.liveOutputs.values) != 0 {
		t.Fatal("acknowledged command retained metadata cache")
	}
}
