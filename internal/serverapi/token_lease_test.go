// Purpose: Verify server token file validation and ownership.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/serverapi.
// Related: internal/serverapi/token_lease.go, cmd/meca/server.go, internal/serverapi/token.go.
package serverapi

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenFileLease(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "server.token")
	first, err := LeaseTokenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if first != nil {
			_ = first.Close()
		}
	})
	if second, err := LeaseTokenFile(path); err == nil {
		second.Close()
		t.Fatal("two servers share a token publisher")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if second, err := LeaseTokenFile(filepath.Join(alias, "server.token")); err == nil {
		second.Close()
		t.Fatal("directory alias bypassed ownership")
	}
	other, err := LeaseTokenFile(filepath.Join(root, "other.token"))
	if err != nil {
		t.Fatal(err)
	}
	other.Close()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	first = nil
	next, err := LeaseTokenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
}

func TestTokenRejectsInvalidTarget(t *testing.T) {
	for _, body := range []string{"", "unrelated content", strings.Repeat("a", 257), strings.Repeat("a", 32) + "\nextra"} {
		path := filepath.Join(t.TempDir(), "token")
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := PublishToken(path, NewToken()); err == nil {
			t.Fatal("invalid existing target was overwritten")
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, []byte(body)) {
			t.Fatal("original invalid target changed", err)
		}
	}
}
