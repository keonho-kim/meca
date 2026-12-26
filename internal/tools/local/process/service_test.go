// Purpose: Exercise independent workspace progress during a live service.
// Pattern: Two owners with a shared gate.
// Usage: go test -race ./internal/tools/local/process.
// Related: internal/tools/local/process/command_start.go.
package process

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

func TestTemporaryServiceReleasesWorkspace(t *testing.T) {
	var gate workspacegate.Gate
	first, closeFirst := workspacegate.Bind(t.Context(), &gate)
	defer closeFirst()
	second, closeSecond := workspacegate.Bind(t.Context(), &gate)
	defer closeSecond()
	var r Registry
	r.Begin(first)
	defer r.End()
	id, err := r.Start(first, Command{Directory: t.TempDir(), Text: "exec sleep 600", Service: true}, CallIdentity{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.ActiveID() != "" {
		t.Fatal("service blocked writes")
	}
	release, err := workspacegate.Acquire(second)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if s, err := r.Wait(first, id, 0); err != nil || s.Status != "running" {
		t.Fatal(s, err)
	}
	if _, err := r.Cancel(first, id); err != nil {
		t.Fatal(err)
	}
}

func TestQueuedShellCanBeStoppedBeforeLaunch(t *testing.T) {
	var gate workspacegate.Gate
	owner, end := workspacegate.Bind(t.Context(), &gate)
	defer end()
	release, err := workspacegate.Acquire(owner)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	worker, closeWorker := workspacegate.Bind(t.Context(), &gate)
	defer closeWorker()
	var r Registry
	r.Begin(worker)
	defer r.End()
	dir := t.TempDir()
	id, err := r.Start(worker, Command{Directory: dir, Text: "touch effect", Env: os.Environ()}, CallIdentity{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if state, err := r.Wait(worker, id, 0); err != nil || state.Status != "waiting" {
		t.Fatal(state, err)
	}
	if _, err = r.Cancel(worker, id); err != nil {
		t.Fatal(err)
	}
	release()
	if _, err = os.Stat(filepath.Join(dir, "effect")); !os.IsNotExist(err) {
		t.Fatal("cancelled command had an effect", err)
	}
}

func TestWaitYieldsToBlockedPeerWithoutEndingCommand(t *testing.T) {
	var gate workspacegate.Gate
	first, done := workspacegate.Bind(t.Context(), &gate)
	defer done()
	second, closeSecond := workspacegate.Bind(t.Context(), &gate)
	defer closeSecond()
	var r Registry
	r.Begin(first)
	defer r.End()
	id, err := r.Start(first, Command{Directory: t.TempDir(), Text: "exec sleep 600"}, CallIdentity{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ready := make(chan error, 1)
	go func() {
		release, err := workspacegate.Acquire(second)
		if release != nil {
			release()
		}
		ready <- err
	}()
	st, err := r.Wait(first, id, DefaultWait)
	if err != nil || !st.Blocking || st.Status != "running" {
		t.Fatal(st, err)
	}
	if _, err = r.Cancel(first, id); err != nil {
		t.Fatal(err)
	}
	if err = <-ready; err != nil {
		t.Fatal(err)
	}
}
