// Purpose: Check a PowerShell write against a Team contribution.
// Pattern: Build-selected platform adapter.
// Usage: Validate preparation and execution on the native runner.
// Related: internal/tools/team/command_admission.go.
package team

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/record"
	room "github.com/keonho-kim/meca/internal/agent/team"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func TestWindowsTeamWrites(t *testing.T) {
	e, _ := admissionPair(t, room.Options{Emit: func(record.Event) error { return nil }}, "")
	home := t.TempDir()
	native, err := local.NewExecutor(e.Project, home, filepath.Join(home, ".meca"), func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer native.Close()
	e.Local = native
	native.BeginCommands(t.Context())
	defer native.StopCommands()
	makeCall := func(command string) tool.Call {
		raw, _ := json.Marshal(map[string]string{"command": command})
		return tool.Call{ID: "test_command", Name: "execute_command", Arguments: raw}
	}
	denied := makeCall("Set-Content -Path 'other.py' -Value hi")
	if op, err := e.Prepare(t.Context(), policy.Directory, denied); err == nil {
		tool.Release(op)
		t.Fatal("write outside owned path was accepted")
	}
	allowed := makeCall("Set-Content -Path 'api.py' -Value hi")
	op, err := e.Prepare(t.Context(), policy.Directory, allowed)
	if err != nil {
		t.Fatal(err)
	}
	defer tool.Release(op)
	if _, err := op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(e.Project, "api.py")); err != nil || len(data) == 0 {
		t.Fatal(err)
	}
}
