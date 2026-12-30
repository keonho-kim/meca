// Purpose: Verify completed tools start collapsed and preserve details through explicit expansion.
// Pattern: Virtual terminal regression tests.
// Usage: go test ./internal/tui/session -run TestAllToolResults.
// Related: internal/tui/transcript/events.go, internal/tui/viewport/viewport.go, internal/tui/session/keys.go.
package session

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestAllToolResultsStartCollapsedAndExpand(t *testing.T) {
	for _, test := range []struct{ name, arguments, output, detail string }{
		{"execute_command", `{"command":"printf detail"}`, `{"Stdout":"command-detail","ExitCode":0,"Status":"exited"}`, "command-detail"},
		{"write_file", `{"path":"hello.txt","content":"file-detail"}`, `{"changed":true}`, "file-detail"},
		{"edit_file", `{"path":"hello.txt","old_text":"old-detail","new_text":"edit-detail"}`, `{"changed":true}`, "edit-detail"},
		{"create_directory", `{"path":"src"}`, `{"changed":true,"created":["src"]}`, "폴더 생성 완료"},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := screenFixture(t)
			event := runrecord.Event{Kind: "tool_succeeded", Text: "done", Call: &toolapi.Call{Name: test.name, Arguments: json.RawMessage(test.arguments)}, Output: json.RawMessage(test.output)}
			if test.name == "write_file" || test.name == "edit_file" {
				event.ChangePreview = "--- old\n+++ hello.txt\n@@ -1 +1 @@\n-old\n+" + test.detail + "\n"
			}
			a.receiveRuntime(&event)
			folded := a.chat.output.Blocks[0].Text
			if !a.chat.output.Collapsed || !strings.Contains(folded, a.language.Text(test.name)) || !strings.Contains(folded, "접힘") {
				t.Fatalf("default output did not stay collapsed: %q", folded)
			}
			a.press(tcell.KeyCtrlO)
			a.render()
			original := a.chat.output.Blocks[0].Text
			if a.chat.output.Collapsed || !strings.Contains(original, test.detail) || original == folded {
				t.Fatalf("tool detail did not expand: %q", original)
			}
			a.press(tcell.KeyCtrlO)
			a.render()
			if a.chat.output.Blocks[0].Text != folded {
				t.Fatal("collapse changed the original summary")
			}
			if !strings.Contains(strings.Join(screenRows(a, 24-a.footerRows), "\n"), "접힘") || !strings.Contains(footerKeyText(a), "Ctrl+O") {
				t.Fatal("fold state or Ctrl+O shortcut was not visible")
			}
			a.press(tcell.KeyCtrlO)
			if a.chat.output.Blocks[0].Text != original {
				t.Fatal("expansion changed the original displayed result")
			}
			if string(event.Output) != test.output || string(event.Call.Arguments) != test.arguments {
				t.Fatal("display folding modified execution facts")
			}
		})
	}
}
