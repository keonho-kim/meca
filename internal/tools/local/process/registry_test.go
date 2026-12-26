// Purpose: Verify wait expiry, owned identities, cancellation and cleanup independently of command duration.
// Pattern: Process lifecycle integration tests.
// Usage: go test -race ./internal/tools/local/process -run TestRegistry.
// Related: internal/tools/local/process/registry.go, internal/tools/local/process/run_unix.go.
package process

import (
	"context"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRegistryDoneWaitsForArchiveAndSurvivesAcknowledgement(t *testing.T) {
	var registry Registry
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	registry.Begin(ctx)
	archiving, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(func() { unblock(); registry.End() })
	registry.Save = func(string, string, Output, error) error { close(archiving); <-release; return nil }
	id, err := registry.Start(ctx, Command{Directory: t.TempDir(), Text: "printf finished", Env: os.Environ()}, CallIdentity{CallID: "call"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	done, err := registry.Done(id)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-archiving:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-done:
		t.Fatal("completion preceded output archival")
	default:
	}
	unblock()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	registry.Acknowledge(id)
	select {
	case <-done:
	default:
		t.Fatal("acknowledgement replaced the completion signal")
	}
	if _, err := registry.Done(id); err == nil {
		t.Fatal("unknown command identity accepted")
	}
}

func TestRegistryWaitDoesNotCancel(t *testing.T) {
	root := t.TempDir()
	release := filepath.Join(root, "release")
	var registry Registry
	registry.Begin(context.Background())
	t.Cleanup(func() { registry.End() })
	registry.Save = func(string, string, Output, error) error { return nil }
	id, err := registry.Start(context.Background(), Command{Directory: root, Text: "printf started; while [ ! -f release ]; do sleep 0.02; done; printf finished", Env: os.Environ()}, CallIdentity{CallID: "call_1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.Wait(context.Background(), id, 0)
	if err != nil || state.Status != "running" {
		t.Fatalf("initial state %+v: %v", state, err)
	}
	ready := make(chan struct{})
	close(ready)
	state, err = registry.Wait(tool.WithObservationWake(t.Context(), ready), id, DefaultWait)
	if err != nil || state.Status != "running" {
		t.Fatalf("instruction stopped the command: %+v %v", state, err)
	}
	if err := os.WriteFile(release, nil, 0600); err != nil {
		t.Fatal(err)
	}
	state, err = registry.Wait(context.Background(), id, time.Second*5)
	if err != nil || state.Status != "exited" || state.ExitCode != 0 {
		t.Fatalf("final state %+v: %v", state, err)
	}
}

func TestRegistryOwnsCancellationAndCapacity(t *testing.T) {
	var registry Registry
	registry.Begin(context.Background())
	registry.Save = func(string, string, Output, error) error { return nil }
	t.Cleanup(func() { registry.End() })
	for range 16 {
		if _, err := registry.Start(context.Background(), Command{Directory: t.TempDir(), Text: "sleep 60", Env: os.Environ()}, CallIdentity{CallID: "call"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := registry.Start(context.Background(), Command{Directory: t.TempDir(), Text: "true", Env: os.Environ()}, CallIdentity{CallID: "extra"}, nil); err == nil {
		t.Fatal("unbounded commands accepted")
	}
	if _, err := registry.Wait(context.Background(), "1", 0); err == nil {
		t.Fatal("OS PID accepted")
	}
	for _, state := range registry.List() {
		result, err := registry.Cancel(context.Background(), state.ID)
		if err != nil || result.Status != "interrupted" {
			t.Fatalf("cancel %+v: %v", result, err)
		}
	}
	registry.End()
	for _, state := range registry.List() {
		if state.Status == "running" {
			t.Fatal("command survived End")
		}
	}
}

func TestRegistryWatcherCancellationLeavesCommandRunning(t *testing.T) {
	var registry Registry
	registry.Begin(context.Background())
	registry.Save = func(string, string, Output, error) error { return nil }
	t.Cleanup(func() { registry.End() })
	id, err := registry.Start(context.Background(), Command{Directory: t.TempDir(), Text: "sleep 60", Env: os.Environ()}, CallIdentity{CallID: "call"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := registry.Wait(ctx, id, time.Minute); err == nil {
		t.Fatal("cancelled watcher waited")
	}
	state, err := registry.Wait(context.Background(), id, 0)
	if err != nil || state.Status != "running" {
		t.Fatalf("watcher killed process %+v: %v", state, err)
	}
}
