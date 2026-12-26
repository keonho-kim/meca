// Purpose: Exercise Swarm resource admission, parent reporting and cancellation.
// Pattern: Controlled session lifecycle with a virtual clock.
// Usage: go test ./internal/commands/teamrequest.
// Related: internal/commands/teamrequest/schedule.go.
package teamrequest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
)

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
		body := fmt.Sprintf(`{"root":"course","tasks":[{"scope":"api","objective":"Build"},{"scope":%q,"objective":"Build"}]}`, second)
		return c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(body)})
	}
	if _, err := prepare("api/."); err == nil {
		t.Fatal("duplicate work in the same directory")
	}
	if _, err := prepare("../outside"); err == nil {
		t.Fatal("allowed scope outside root")
	}
	if _, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"root":" /Users/me","tasks":[{"objective":"Build"}]}`)}); err == nil || !strings.Contains(err.Error(), "root") {
		t.Fatal("missed malformed root", err)
	}
	for _, tc := range []struct {
		dir     string
		allowed bool
	}{{root, true}, {filepath.Join(root, "sub"), true}, {home, false}, {root + "/sub/../other", false}} {
		body, _ := json.Marshal(map[string]any{"tasks": []map[string]string{{"objective": "Review", "scope": tc.dir}}})
		_, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: body})
		if (err == nil) != tc.allowed {
			t.Fatal("absolute scope boundary", tc.allowed, err)
		}
	}
	op, err := prepare("web")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "course")); !os.IsNotExist(err) {
		t.Fatal("preparation created output")
	}
	if _, err := op.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.Close()
	for _, name := range []string{"api", "web"} {
		info, err := os.Stat(filepath.Join(root, "course", name))
		if err != nil || !info.IsDir() {
			t.Fatal(name, err)
		}
	}
}

func TestSwarmRootWaitsForActiveSubdirectory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		free := make(chan struct{})
		s := &Service{Spawn: func(ctx context.Context, task work.Task) (Worker, error) {
			mode := task.Mode
			if mode == "single" {
				select {
				case <-ctx.Done():
					return Worker{}, ctx.Err()
				case <-free:
				}
			}
			return Worker{}, errors.New("no worker")
		}}
		c := &coordinator{service: s}
		c.base.Vault = &credentials.Vault{}
		c.base.Config.SwarmConcurrency = 2
		root, home := t.TempDir(), t.TempDir()
		s.Workspace = func() (*filesystem.Boundary, error) { return filesystem.New(root, home, filepath.Join(home, ".meca")) }
		op, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"root":"study-with-go","tasks":[{"scope":"projects/api","objective":"Prepare API"}]}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = op.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
		project := filepath.Dir(filepath.Dir(c.jobs[1].directory))
		write := func(path string) error {
			return c.CheckParent(tool.Call{Name: "write_file"}, tool.Preparation{Paths: []string{filepath.Join(project, path)}})
		}
		offered := func(name string) bool {
			defs, _ := c.ParentTools([]tool.Definition{{Name: name}})
			return slices.ContainsFunc(defs, func(d tool.Definition) bool { return d.Name == name })
		}
		if !offered("write_file") || offered("execute_command") || write("index.html") != nil || write("projects/api/main.go") == nil || c.CheckParent(tool.Call{Name: "execute_command"}, tool.Preparation{}) == nil {
			close(free)
			c.Close()
			t.Fatal("parent workspace ownership not enforced")
		}
		b, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"root":"study-with-go","tasks":[{"team":2,"objective":"Integrate the site"}]}`)})
		if err != nil {
			close(free)
			c.Close()
			t.Fatal(err)
		}
		if _, err := b.Execute(t.Context()); err != nil {
			close(free)
			c.Close()
			t.Fatal(err)
		}
		defer c.Close()
		synctest.Wait()
		row := s.Assignments()[1]
		shared := offered("write_file")
		close(free)
		synctest.Wait()
		if shared || row.Status != "queued" || row.Phase != "dependency" || s.Assignments()[1].Status != "failed" || !c.Ready() || write("projects/api/main.go") != nil {
			t.Fatal(row, s.Assignments())
		}
		stop := tool.Call{Name: "stop", Arguments: json.RawMessage(`{"task":1}`)}
		op, err = c.Prepare(t.Context(), policy.System, stop)
		if err != nil {
			t.Fatal(err)
		}
		result, err := op.Execute(t.Context())
		if err == nil {
			result.Content, err = result.Await(t.Context())
		}
		var reports []report
		if err != nil || json.Unmarshal(result.Content, &reports) != nil || len(reports) != 2 || reports[0].Status != "failed" || c.Pending() {
			t.Fatal("late stop lost the original reports", string(result.Content), err)
		}
		if _, err := c.Prepare(t.Context(), policy.System, stop); err == nil {
			t.Fatal("accepted a stop for an already delivered result")
		}
	})
}

func TestSwarmAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		started := make(chan string, 5)
		service := &Service{Spawn: func(ctx context.Context, task work.Task) (Worker, error) {
			mode := task.Mode
			started <- mode
			<-ctx.Done()
			return Worker{}, ctx.Err()
		}}
		c := &coordinator{service: service}
		wake := make(chan struct{}, 1)
		c.base.SteeringReady = wake
		c.base.Config.SwarmConcurrency = 5
		c.base.Vault = &credentials.Vault{}
		b := batch{owner: c, Tasks: []assignment{{Mode: "team"}, {Mode: "single"}, {Mode: "team"}, {Mode: "single"}, {Mode: "single"}}}
		recoverAt := time.Now().Add(time.Second)
		c.pressure = func() (bool, error) { return time.Now().Before(recoverAt), nil }
		if _, err := b.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		c.phase(0, "model", "", "")
		synctest.Wait()
		if len(started) != 1 || <-started != "team" || service.Assignments()[1].Phase != "memory" {
			t.Fatal(service.Assignments())
		}

		time.Sleep(time.Second)
		synctest.Wait()
		if len(started) != 4 || service.Assignments()[4].Status != "running" {
			t.Fatal(service.Assignments())
		}
		// A user question must wake a parent without cancelling any workers.
		wake <- struct{}{}
		body, err := c.Await(ctx)
		if err != nil || strings.Count(body, `"status":"running"`) != 5 {
			t.Fatal(body, err)
		}
		time.Sleep(35 * time.Second)
		synctest.Wait()
		if service.Assignments()[0].Phase != "quiet" {
			t.Fatal("silent model remained active")
		}
		// A parent failure can close the coordinator before its context is cancelled.
		c.Close()
		cancel()
		for _, a := range service.Assignments() {
			if a.Status != work.Suspended || a.LaunchedMillis == nil || a.FinishedMillis == nil || a.QueuedMillis > *a.LaunchedMillis || *a.LaunchedMillis > *a.FinishedMillis {
				t.Fatal(a)
			}
		}
	})
}

func TestReportReleasesOnlyItsConsumerBeforeCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := &coordinator{service: &Service{Spawn: func(ctx context.Context, _ work.Task) (Worker, error) {
			<-ctx.Done()
			return Worker{}, ctx.Err()
		}}}
		c.base.Config.SwarmConcurrency = 3
		c.base.Vault = &credentials.Vault{}
		c.pressure = func() (bool, error) { return false, nil }
		defer c.Close()
		op, err := c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"tasks":[{"objective":"API"},{"objective":"client","afterReport":1},{"objective":"integration","after":1}]}`)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = op.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
		c.delivered(3, 2)
		if c.service.Assignments()[1].Status != "queued" {
			t.Fatal("wrong producer")
		}
		c.delivered(1, 2)
		c.delivered(1, 2)
		rows := c.service.Assignments()
		if rows[0].Status != "running" || rows[1].Status != "running" || rows[2].Status != "queued" || rows[2].Attempt != 0 || rows[1].Attempt != 1 {
			t.Fatal(rows)
		}
	})
}

func TestSwarmReportsFailuresAndRejectsStaleDelegation(t *testing.T) {
	var starts atomic.Int32
	c := &coordinator{service: &Service{Spawn: func(context.Context, work.Task) (Worker, error) {
		starts.Add(1)
		return Worker{}, errors.New("cannot open child")
	}}}
	c.base.Vault = &credentials.Vault{}
	c.base.Config.SwarmConcurrency = 2
	defer c.Close()
	tasks := []assignment{{Mode: "single", Objective: "inspect"}, {Mode: "single", Objective: "review"}}
	first, second := batch{owner: c, Tasks: tasks}, batch{owner: c, Tasks: tasks}
	result, err := first.Execute(t.Context())
	if err != nil || !result.Started {
		t.Fatal("parent cannot report failures", err)
	}
	body, err := c.Await(t.Context())
	var reports []report
	if err != nil || json.Unmarshal([]byte(body), &reports) != nil || len(reports) != 2 || reports[0].Status != "failed" || reports[1].Status != "failed" || c.Pending() {
		t.Fatal("automatic join did not deliver both failures once", body, err)
	}
	result, err = second.Execute(t.Context())
	if err == nil || result.Started || starts.Load() != 2 {
		t.Fatal("repeated delegation started children", err, starts.Load())
	}
}

func TestSwarmBatchLimitAndSelectiveRetry(t *testing.T) {
	c := &coordinator{service: &Service{Spawn: func(context.Context, work.Task) (Worker, error) {
		return Worker{}, errors.New("cannot start")
	}}}
	c.base.Vault = &credentials.Vault{}
	c.base.Config.SwarmConcurrency = 16
	defer c.Close()
	prepare := func(first, count int) (tool.Execution, error) {
		tasks := make([]map[string]string, count)
		for i := range tasks {
			tasks[i] = map[string]string{"objective": fmt.Sprintf("inspect %d", first+i)}
		}
		body, err := json.Marshal(map[string]any{"tasks": tasks})
		if err != nil {
			t.Fatal(err)
		}
		return c.Prepare(t.Context(), policy.System, tool.Call{Name: "delegate", Arguments: body})
	}
	invalid := tool.Call{Name: "delegate", Arguments: json.RawMessage(`{"tasks":[{"objective":"first","after":1},{"team":"true","after":2,"session":"bogus"}]}`)}
	_, err := c.Prepare(t.Context(), policy.System, invalid)
	if err == nil || !strings.Contains(err.Error(), "tasks[1].after") || !strings.Contains(err.Error(), "tasks[2].team") || !strings.Contains(err.Error(), "tasks[2].session") || !strings.Contains(err.Error(), "tasks[2].objective") || len(c.service.Assignments()) != 0 {
		t.Fatal("incomplete or partially executed task list", err)
	}
	if _, err := prepare(1, 17); err == nil {
		t.Fatal("exceeded the configured limit")
	}
	submit := func(first, count int) {
		op, err := prepare(first, count)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := op.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
		for c.Pending() {
			if _, err = c.Await(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	}
	submit(1, 16)
	rows := c.service.Assignments()
	if len(rows) != 16 {
		t.Fatal(rows)
	}
	submit(2, 1)
	submit(17, 1)
	updated := c.service.Assignments()
	if len(updated) != 17 || updated[1].ID != rows[1].ID || updated[1].Attempt != 2 || updated[0] != rows[0] {
		t.Fatal(updated)
	}
	submit(18, 16)
	submit(34, 14)
	submit(48, 16)
	for range 3 {
		submit(2, 1)
	}
	rows = c.service.Assignments()
	if len(rows) != 63 || rows[1].Attempt != 5 || rows[62].Title != "inspect 63" {
		t.Fatal("missing assignment or retry", len(rows))
	}
}
