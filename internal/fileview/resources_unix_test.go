//go:build unix

// Purpose: Reject blocking special files during preview and directory reads.
// Pattern: Filesystem resource regression tests.
// Usage: go test -race ./internal/fileview.
// Related: internal/fileview/preview.go, internal/fileview/directory.go.
package fileview

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/policy"
	"golang.org/x/sys/unix"
)

func TestSpecialFileReadDoesNotBlock(t *testing.T) {
	for _, directory := range []bool{false, true} {
		t.Run(fmt.Sprint(directory), func(t *testing.T) {
			base := t.TempDir()
			path := filepath.Join(base, "pipe")
			if err := unix.Mkfifo(path, 0600); err != nil {
				t.Fatal(err)
			}
			root, err := os.OpenRoot(base)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			reader := NewGuarded(base, nil, func(policy.Scope, string) (Target, error) {
				return Target{Absolute: path, Relative: "pipe", Root: root}, nil
			}, func(s string) string { return s })
			done := make(chan error, 1)
			go func() {
				if directory {
					_, err := reader.Directory(t.Context(), policy.System, "pipe", 0, 100, "")
					done <- err
				} else {
					_, err := reader.Preview(t.Context(), policy.System, "pipe")
					done <- err
				}
			}()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("special file accepted")
				}
			case <-time.After(200 * time.Millisecond):
				peer, err := os.OpenFile(path, os.O_RDWR|unix.O_NONBLOCK, 0600)
				if err != nil {
					t.Fatal(err)
				}
				<-done
				peer.Close()
				t.Fatal("special-file open ignored cancellation ownership")
			}
		})
	}
}
