// Purpose: Preserve actionable credential permission failures through the public vault boundary.
// Pattern: Filesystem-backed credential recovery test.
// Usage: go test ./internal/config/credentials -run TestLocalCredentialPermissionRecovery.
// Related: internal/config/credentials/persistence.go, internal/diagnostics/fault/error.go.
package credentials

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/testfs"
)

func TestLocalCredentialPermissionRecovery(t *testing.T) {
	v := &Vault{State: t.TempDir()}
	if err := v.Set(t.Context(), "provider", "scope", "fixture-api-key"); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(v.State, "credential-keys")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if err := testfs.Expose(filepath.Join(directory, entry.Name()), false); err != nil {
			t.Fatal(err)
		}
	}
	_, err = v.Get(t.Context(), "provider", "scope")
	if fault.Code(err) != diag.FailedPrecondition {
		t.Fatalf("permission failure lost its cause: %v", err)
	}
	if message := fault.PublicMessage(err, v.Redact); !strings.Contains(message, "credential-keys/keys.db") {
		t.Fatalf("permission repair is not explained: %s", message)
	}
	if err := v.Set(t.Context(), "provider", "scope", "replacement-fixture"); fault.Code(err) != diag.FailedPrecondition {
		t.Fatalf("write permission failure lost its cause: %v", err)
	}
	for _, entry := range entries {
		if err := testfs.PrivateFile(filepath.Join(directory, entry.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := v.Get(t.Context(), "provider", "scope"); err != nil || got != "fixture-api-key" {
		t.Fatal("permission repair did not restore access", err)
	}
}

func TestLocalCredentialMissingKeyRecovery(t *testing.T) {
	v := &Vault{State: t.TempDir()}
	if err := v.Set(t.Context(), "provider", "scope", "fixture-api-key"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(v.State, "credential-keys", "keys.db")
	backup := path + ".backup"
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	_, err := v.Get(t.Context(), "provider", "scope")
	if !errors.Is(err, os.ErrNotExist) || fault.Code(err) != diag.NotFound {
		t.Fatalf("missing encryption key lost its diagnosis: %v", err)
	}
	if message := fault.PublicMessage(err, v.Redact); !strings.Contains(message, "backup") {
		t.Fatalf("missing encryption key did not explain recovery: %s", message)
	}
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Get(t.Context(), "provider", "scope"); err != nil || got != "fixture-api-key" {
		t.Fatal("key database restoration did not restore access", err)
	}
}
