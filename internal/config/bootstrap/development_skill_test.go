// Purpose: Verify the installed engineering skills, reference reads and customized resources.
// Pattern: Installed skill contract tests through the real reader.
// Usage: The concurrent bootstrap test checks the published bundle once.
// Related: internal/config/bootstrap/skills.go, internal/config/bootstrap/defaults, internal/skills/reader.go, internal/skills/resources.go.
package bootstrap

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func readDevelopmentSkills(t *testing.T, home string) {
	t.Helper()
	r := skills.New(t.TempDir(), home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	page, err := r.List(t.Context(), "", 32)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"architecture", "backend", "frontend", "design", "engineering"} {
		id := "meca:" + name
		found := false
		for _, item := range page.Items {
			if item.ID == id && !item.ManualOnly {
				found = true
				break
			}
		}
		if !found {
			t.Fatal("not discoverable", id)
		}
		doc, err := r.Load(t.Context(), instruction.Selector{ID: id}, false)
		if err != nil || doc.Name != name || doc.Revision == "" || doc.Body == "" {
			t.Fatal(id, err)
		}
		checkResourceLinks(t, r, home, doc)
	}
}

func checkResourceLinks(t *testing.T, r *skills.Reader, home string, doc instruction.Document) {
	t.Helper()
	links := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	seen := map[string]bool{"SKILL.md": true}
	queue := []string{"SKILL.md"}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		body := readDevelopmentResource(t, r, doc.ID, home, name)
		if path.Ext(name) == ".md" && len(body) > 8<<10 {
			t.Fatalf("development instruction %s exceeds its 8KiB context budget", name)
		}
		for _, link := range links.FindAllStringSubmatch(body, -1) {
			target := strings.SplitN(link[1], "#", 2)[0]
			if target == "" || strings.Contains(target, "://") {
				continue
			}
			if path.IsAbs(target) {
				t.Fatalf("absolute reference in %s: %s", name, target)
			}
			target = path.Clean(path.Join(path.Dir(name), target))
			if target != "SKILL.md" && target != "NOTICE.md" && target != "LICENSE.txt" && !strings.HasPrefix(target, "references/") && !strings.HasPrefix(target, "assets/examples/") && !strings.HasPrefix(target, "scripts/") {
				t.Fatalf("instruction link leaves the reference tree: %s -> %s", name, target)
			}
			if !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}
	for _, name := range []string{"LICENSE.txt", "NOTICE.md"} {
		readDevelopmentResource(t, r, doc.ID, home, name)
	}
	base := "defaults/" + doc.Name
	if err := fs.WalkDir(defaultSkillFiles, base, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || path.Base(name) == "LICENSE.txt" || path.Base(name) == "NOTICE.md" {
			return nil
		}
		relative := strings.TrimPrefix(name, base+"/")
		if !seen[relative] {
			t.Errorf("unreachable resource %s", name)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func readDevelopmentResource(t *testing.T, r *skills.Reader, id, home, name string) string {
	t.Helper()
	var body strings.Builder
	var offset, total int64
	var revision string
	for {
		page, err := r.ReadFile(t.Context(), id, name, offset, skills.MaxResourceBytes, revision)
		if err != nil || page.TotalBytes < 1 || page.TotalBytes > 1<<20 || offset > 0 && page.TotalBytes != total {
			t.Fatalf("bundled resource %s is unreadable or exceeds 1MiB: %+v %v", name, page, err)
		}
		total = page.TotalBytes
		revision = page.Revision
		if page.Binary {
			media := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp"}
			if offset != 0 || page.NextOffset != 0 || media[path.Ext(name)] != page.MediaType {
				t.Fatalf("unexpected binary resource %s: %+v", name, page)
			}
			break
		}
		if page.Text == "" {
			t.Fatalf("empty text page in %s at %d", name, offset)
		}
		body.WriteString(page.Text)
		if page.NextOffset == 0 {
			break
		}
		if page.NextOffset <= offset || page.NextOffset >= total {
			t.Fatalf("resource %s made no paging progress: %+v", name, page)
		}
		offset = page.NextOffset
	}
	info, err := os.Lstat(filepath.Join(home, ".meca/skills", strings.TrimPrefix(id, "meca:"), name))
	if err != nil || info.Mode().Perm() != 0600 || !info.Mode().IsRegular() {
		t.Fatal(name, info, err)
	}
	content := body.String()
	linkText := content
	if name == "assets/examples/shared/icons.svg" {
		// The SVG namespace identifies the vocabulary used by the sprite.
		linkText = strings.Replace(linkText, `xmlns="http://www.w3.org/2000/svg"`, "", 1)
	}
	if strings.HasPrefix(name, "assets/") && externalSkillLink.MatchString(linkText) {
		t.Fatalf("development resource %s contains an external link", name)
	}
	return content
}

func TestBootstrapPreservesAndRestoresDevelopmentResources(t *testing.T) {
	home := t.TempDir()
	previous := filepath.Join(home, ".meca/skills/custom-review/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(previous), 0700); err != nil {
		t.Fatal(err)
	}
	userSkill := []byte("---\nname: custom-review\ndescription: User-owned instructions.\n---\nKeep this skill.\n")
	if err := os.WriteFile(previous, userSkill, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(home, ".meca/skills/design")
	custom := []byte(strings.Repeat("User-owned motion guidance.\n", 3000))
	path := filepath.Join(directory, "references/ui/motion.md")
	if err := os.WriteFile(path, custom, 0600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(directory, "scripts/layout-check.js")
	customScript := []byte("// User-owned diagnostic.\n")
	if err := os.WriteFile(script, customScript, 0600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(home, ".meca/skills/backend/references/storage.md")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	missingScript := filepath.Join(directory, "scripts/motion-check.js")
	if err := os.Remove(missingScript); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(t.Context(), home); err != nil {
		t.Fatal(err)
	}
	reader := skills.New(t.TempDir(), home, skills.Options{Redact: func(s string) string { return s }, Check: func(string) error { return nil }})
	if got := readDevelopmentResource(t, reader, "meca:design", home, "references/ui/motion.md"); got != string(custom) {
		t.Fatal("edited resource changed during initialization or paging")
	}
	if body, err := os.ReadFile(script); err != nil || string(body) != string(customScript) {
		t.Fatal("development diagnostic edit was overwritten", err)
	}
	if body, err := os.ReadFile(missing); err != nil || len(body) == 0 {
		t.Fatal("missing development resource was not restored", err)
	}
	if body, err := os.ReadFile(missingScript); err != nil || len(body) == 0 {
		t.Fatal("missing development diagnostic was not restored", err)
	}
	if body, err := os.ReadFile(previous); err != nil || string(body) != string(userSkill) {
		t.Fatal("previous user-owned skill was changed", err)
	}
}
