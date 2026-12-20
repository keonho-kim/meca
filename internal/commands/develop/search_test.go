// Purpose: Verify the installed development search command finds current local references.
// Pattern: Command integration tests over a disposable installed skill.
// Usage: go test ./internal/commands/develop.
// Related: internal/commands/develop/search.go, internal/skills/search/search.go.
package develop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

type resultWriter func([]byte) (int, error)

func (w resultWriter) Write(b []byte) (int, error) { return w(b) }

func TestDevelopmentSearch(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home with spaces")
	write := func(name, body string) {
		t.Helper()
		file := filepath.Join(home, ".meca", "skills", name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"architecture", "frontend", "backend"} {
		write(name+"/SKILL.md", "---\nname: "+name+"\ndescription: Reference guide\n---\n")
	}
	write("frontend/references/list.md", "# Infinite scrolling\nFor long timelines.\n")
	write("frontend/references/applications/demo.md", "# Infinite scroll\n")
	write("backend/references/input.md", "# Input filtering\nCheck SSRF.\n")
	search := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := Run(t.Context(), home, args, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	t.Run("rank and scope", func(t *testing.T) {
		joined := search("INFINITE SCROLL")
		if !strings.Contains(joined, "meca:frontend references/list.md:") || joined != search("infinite scroll") {
			t.Fatal(joined)
		}
		if got := search("--skill", "meca:frontend", "timelines"); !strings.Contains(got, "references/list.md:") {
			t.Fatal(got)
		}
		for _, q := range []string{"SSR", "무한스크롤미등록어"} {
			if got := search(q); strings.Contains(got, "meca:") {
				t.Fatalf("partial word match for %q: %s", q, got)
			}
		}
		if got := search("--skill", "backend", "timelines"); strings.Contains(got, "meca:") {
			t.Fatal(got)
		}
		if err := Run(t.Context(), home, []string{"--skill", "../backend", "API"}, io.Discard); err == nil {
			t.Fatal("accepted an arbitrary path")
		}
	})

	t.Run("edited sections and bounded output", func(t *testing.T) {
		const path = "architecture/references/local notes.md"
		write(path, "# Notes\n~~~\n## hidden\n~~~\nuniqueexcerpt "+strings.Repeat("한", 90))
		if got := search("uniqueexcerpt"); !utf8.ValidString(got) || !strings.Contains(got, "local notes.md: Notes") || !strings.Contains(got, "한") {
			t.Fatal(got)
		}
		write(path, "# Notes\n## Updated\nfixture.literal[0].needle\n")
		if got := search("fixture.literal[0].needle"); !strings.Contains(got, "local notes.md: Notes") {
			t.Fatal(got)
		}
		for i := range 11 {
			write(fmt.Sprintf("backend/references/%02d.md", i), "# Cache\n")
		}
		if got := search("cache"); strings.Count(got, "meca:backend ") != 5 {
			t.Fatalf("expected one bounded page: %s", got)
		}
	})

	t.Run("no linked resources", func(t *testing.T) {
		outside := t.TempDir()
		file := filepath.Join(outside, "outside.md")
		if err := os.WriteFile(file, []byte("# outsideonly"), 0600); err != nil {
			t.Fatal(err)
		}
		refs := filepath.Join(home, ".meca/skills/architecture/references")
		for name, target := range map[string]string{"external.md": file, "linked": outside} {
			if err := os.Symlink(target, filepath.Join(refs, name)); err != nil {
				t.Fatal(err)
			}
		}
		if got := search("outsideonly"); strings.Contains(got, "meca:") {
			t.Fatal("search followed an external link")
		}
	})

	t.Run("lease released after cancellation", func(t *testing.T) {
		root, err := os.OpenRoot(home)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		output := resultWriter(func(b []byte) (int, error) {
			lease, err := statefs.Lease(root, true)
			if err == nil {
				lease.Close()
				t.Fatal("installation could replace references during search")
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				t.Fatal(err)
			}
			cancel()
			return len(b), nil
		})
		if err := Run(ctx, home, []string{"infinite scroll"}, output); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		lease, err := statefs.Lease(root, true)
		if err != nil {
			t.Fatal(err)
		}
		lease.Close()
	})
}
