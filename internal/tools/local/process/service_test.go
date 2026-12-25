// Purpose: Exercise independent workspace progress during a live service.
// Pattern: Two owners with a shared gate.
// Usage: go test -race ./internal/tools/local/process.
// Related: internal/tools/local/process/command_start.go.
package process

import (
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
	"testing"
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
	id, err := r.Start(first, Command{Directory: t.TempDir(), Text: "exec sleep 600", Service: true}, CallIdentity{})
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
