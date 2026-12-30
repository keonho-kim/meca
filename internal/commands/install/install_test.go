// Purpose: Verify preparation, migration recovery and credential-directory safety.
// Pattern: Filesystem lifecycle integration tests.
// Usage: go test ./internal/commands/install.
// Related: internal/commands/install/install.go, internal/commands/install/uninstall.go.
package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

func options(t *testing.T, shell string) Options {
	t.Helper()
	home := t.TempDir()
	executable := filepath.Join(t.TempDir(), "meca")
	if err := os.WriteFile(executable, []byte("test executable"), 0755); err != nil {
		t.Fatal(err)
	}
	return Options{Home: home, Executable: executable, Shell: shell, Path: "/usr/bin:/bin"}
}

func TestInstallPreparesExtensionAfterMigrationRecovery(t *testing.T) {
	o := options(t, "/bin/sh")
	prepared, migrated := false, false
	o.MigrateState = func(ctx context.Context, state string) error {
		if _, err := os.Stat(BinaryPath(o.Home)); err != nil {
			t.Fatal("migration ran before binary publication", err)
		}
		if err := Uninstall(ctx, o.Home); !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Fatalf("uninstall during migration: %v", err)
		}
		migrated = true
		return nil
	}
	o.PrepareExtension = func(ctx context.Context, state string) error {
		if !migrated {
			t.Fatal("extension ran before session migration")
		}
		if state != filepath.Join(o.Home, statefs.DirectoryName) {
			t.Fatalf("unexpected extension state: %s", state)
		}
		files := []string{BinaryPath(o.Home), filepath.Join(state, "config.toml")}
		if runtime.GOOS != "windows" {
			files = append(files, filepath.Join(o.Home, ".profile"))
		}
		for _, name := range files {
			if _, err := os.Stat(name); err != nil {
				t.Fatal(err)
			}
		}
		if err := Uninstall(ctx, o.Home); !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Fatalf("uninstall during extension preparation: %v", err)
		}
		prepared = true
		return nil
	}

	migrate := o.MigrateState
	blocked := errors.New("session migration blocked")
	o.MigrateState = func(context.Context, string) error { return blocked }
	if _, err := Install(t.Context(), o); !errors.Is(err, blocked) || prepared {
		t.Fatalf("failed migration must stop before extension setup: %v", err)
	}
	if _, err := os.Stat(BinaryPath(o.Home)); err != nil {
		t.Fatalf("new executable unavailable for recovery: %v", err)
	}
	o.MigrateState = migrate
	if _, err := Install(t.Context(), o); err != nil || !prepared || !migrated {
		t.Fatalf("retry: migrated=%t extension=%t: %v", migrated, prepared, err)
	}
}

func TestInstallRejectsUnsafeCredentialDirectory(t *testing.T) {
	o := options(t, "/bin/sh")
	state := filepath.Join(o.Home, ".meca")
	if err := os.Mkdir(state, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(state, "credential-keys")); err != nil {
		t.Fatal(err)
	}
	if result, err := Install(t.Context(), o); err == nil || result.Binary != "" {
		t.Fatal("installation accepted a redirected credential directory", err)
	}
	if _, err := os.Stat(BinaryPath(o.Home)); !os.IsNotExist(err) {
		t.Fatal("installation published a binary after credential preparation failed", err)
	}
}
