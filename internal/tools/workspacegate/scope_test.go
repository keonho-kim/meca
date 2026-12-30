// Purpose: Verify disjoint writes progress while ancestors and unrestricted commands remain exclusive.
// Pattern: Deterministic lease concurrency regression tests.
// Usage: go test -race ./internal/tools/workspacegate.
// Related: internal/tools/workspacegate/gate.go, internal/commands/server/file_effect.go.
package workspacegate

import (
	"context"
	"path/filepath"
	"testing"
	"testing/synctest"
)

func TestDisjointScopesDoNotBlockAndBroadWaitersKeepPriority(t *testing.T) {
	root := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		var gate Gate
		first, endFirst := BindPaths(t.Context(), &gate, []string{filepath.Join(root, "a")})
		defer endFirst()
		if err := hold(t, first); err != nil {
			t.Fatal(err)
		}
		second, endSecond := BindPaths(t.Context(), &gate, []string{filepath.Join(root, "b")})
		defer endSecond()
		secondHold, err := Acquire(second)
		if err != nil {
			t.Fatal(err)
		}
		secondHold()
		broad, endBroad := Bind(t.Context(), &gate)
		defer endBroad()
		admitted := make(chan error, 1)
		go func() { admitted <- hold(t, broad) }()
		synctest.Wait()
		ctx, cancel := context.WithCancel(second)
		defer cancel()
		later := make(chan error, 1)
		go func() { later <- hold(t, ctx) }()
		synctest.Wait()
		select {
		case <-later:
			t.Fatal("new scope bypassed an earlier unrestricted command")
		default:
		}
		cancel()
		if err := <-later; err != context.Canceled {
			t.Fatal(err)
		}
		endFirst()
		if err := <-admitted; err != nil {
			t.Fatal(err)
		}
	})
}

func TestScopedFilesShareAccessButCommandsWait(t *testing.T) {
	root := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		var g Gate
		first, drop := Fork(t.Context(), &g)
		defer drop()
		first, unbind := BindDirectory(first, filepath.Join(root, "api"))
		defer unbind()
		other, release := Fork(t.Context(), &g)
		defer release()
		other, clear := BindDirectory(other, filepath.Join(root, "web"))
		defer clear()
		left, err := AcquireFile(first)
		if err != nil {
			t.Fatal(err)
		}
		defer left()
		right, err := AcquireFile(other)
		if err != nil {
			t.Fatal(err)
		}
		right()
		ctx, cancel := context.WithCancel(other)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- hold(t, ctx) }()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("shell bypassed file writer")
		default:
		}
		left()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func TestAncestorAndChildScopesConflict(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "child")
	for _, paths := range [][2]string{{parent, child}, {child, parent}} {
		synctest.Test(t, func(t *testing.T) {
			var gate Gate
			owner, end := BindPaths(t.Context(), &gate, []string{paths[0]})
			defer end()
			if err := hold(t, owner); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			other, stop := BindPaths(ctx, &gate, []string{paths[1]})
			defer stop()
			done := make(chan error, 1)
			go func() { done <- hold(t, other) }()
			synctest.Wait()
			cancel()
			if err := <-done; err != context.Canceled {
				t.Fatalf("overlapping scope entered: %v", err)
			}
		})
	}
}
