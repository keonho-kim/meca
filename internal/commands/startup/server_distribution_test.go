//go:build server

// Purpose: Verify API-only startup rejects local presentation before opening project state.
// Pattern: Distribution boundary contract tests.
// Usage: go test -tags=godbus_no_tcp,server ./internal/commands/startup.
// Related: internal/commands/startup/parse.go, internal/commands/startup/server.go.
package startup

import (
	"strings"
	"testing"
)

func TestServerDistributionRejectsLocalModes(t *testing.T) {
	for _, args := range [][]string{
		nil, {"resume"}, {"config"}, {"--print", "hello"}, {"--format", "json", "hello"},
		{"--export", "--session", "session_test"}, {"--diagnose"},
		{"--server", "--ui"}, {"--server", "--ui=false"},
	} {
		_, err := Parse(args, "/missing/project")
		if err == nil || !strings.Contains(err.Error(), "distribution") {
			t.Fatalf("unsupported API-only invocation %v: %v", args, err)
		}
	}
}
