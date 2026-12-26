// Purpose: Check Swarm directory boundaries and conflict handling before any assignments launch.
// Pattern: Filesystem fixtures with a local spawn stub.
// Usage: go test ./internal/commands/teamrequest.
// Related: internal/commands/teamrequest/directories.go.
package teamrequest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config/credentials"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/runtime/task"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
)

type savedDirectory struct {
	task.Ledger
	path string
}

func (s savedDirectory) LoadTask(context.Context, int) (work.Task, error) {
	return work.Task{ID: 1, Session: "old", Mode: "single", State: "completed", Objective: "Draft", Directory: s.path}, nil
}

func TestDelegationAllocatesIndependentDirectories(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	s := &Service{Workspace: func() (*filesystem.Boundary, error) { return filesystem.New(root, home, filepath.Join(home, ".meca")) }, Spawn: func(context.Context, work.Task) (Worker, error) {
		return Worker{}, errors.New("stop after directory setup")
	}}
	c := &coordinator{service: s}
	c.base.Vault = &credentials.Vault{}
	c.base.Config.SwarmConcurrency = 2
	c.base.Session.ProjectRoot = root
	for _, tc := range []struct {
		path    string
		allowed bool
	}{{root, true}, {home, false}} {
		body, _ := json.Marshal(map[string]any{"root": tc.path, "tasks": []map[string]string{{"objective": "Inspect"}}})
		_, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: body})
		if (err == nil) != tc.allowed {
			t.Fatal("project root boundary", tc.allowed, err)
		}
	}
	prepare := func(second string) (tool.Execution, error) {
		body := fmt.Sprintf(`{"root":"course","tasks":[{"directory":"api","objective":"Build"},{"directory":%q,"objective":"Build"}]}`, second)
		return c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(body)})
	}
	if _, err := prepare("api/."); err == nil {
		t.Fatal("duplicate work in the same directory")
	}
	if _, err := prepare("../outside"); err == nil {
		t.Fatal("allowed directory outside root")
	}
	if _, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"root":" /Users/me","tasks":[{"objective":"Build"}]}`)}); err == nil || !strings.Contains(err.Error(), "root") {
		t.Fatal("missed malformed root", err)
	}
	for _, tc := range []struct {
		dir     string
		allowed bool
	}{{root, true}, {filepath.Join(root, "sub"), true}, {home, false}, {root + "/sub/../other", false}} {
		body, _ := json.Marshal(map[string]any{"tasks": []map[string]string{{"objective": "Review", "directory": tc.dir}}})
		_, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: body})
		if (err == nil) != tc.allowed {
			t.Fatal("absolute directory boundary", tc.allowed, err)
		}
	}
	if _, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"tasks":[{"objective":"Build","scope":"app.js"}]}`)}); err == nil {
		t.Fatal("accepted obsolete scope argument")
	}
	blocked, err := prepare("app.js")
	if err != nil {
		t.Fatal(err)
	}
	course := filepath.Join(root, "course")
	if err := os.Mkdir(course, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(course, "app.js")
	if err := os.WriteFile(file, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"app.js", "app.js/client"} {
		if _, err := prepare(path); fault.Code(err) != diag.Conflict {
			t.Fatal(path, err)
		}
	}
	savedPath, err := filesystem.Canonical(file)
	if err != nil {
		t.Fatal(err)
	}
	c.maxID, c.reader = 1, savedDirectory{path: savedPath}
	if _, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "resume_task", Arguments: json.RawMessage(`{"task":1,"message":"Revise"}`)}); fault.Code(err) != diag.Conflict {
		t.Fatal("widened an unavailable working directory on resume", err)
	}
	c.maxID, c.reader = 0, nil
	if _, err := blocked.Execute(t.Context()); fault.Code(err) != diag.Conflict {
		t.Fatal("did not recheck conflicting file on launch", err)
	}
	if _, err := os.Stat(filepath.Join(course, "api")); !os.IsNotExist(err) {
		t.Fatal("created partial work directories")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "keep" {
		t.Fatal("modified the existing file", err)
	}
	op, err := prepare("web.v2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(course, "web.v2")); !os.IsNotExist(err) {
		t.Fatal("preparation created output")
	}
	if _, err := op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.Close()
	for _, name := range []string{"api", "web.v2"} {
		info, err := os.Stat(filepath.Join(root, "course", name))
		if err != nil || !info.IsDir() {
			t.Fatal(name, err)
		}
	}
}
