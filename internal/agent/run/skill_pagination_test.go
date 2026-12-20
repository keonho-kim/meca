// Purpose: Exercise typed skill discovery, path loading and versioned reference pagination.
// Pattern: Runtime integration test using real local tools and scripted model decisions.
// Usage: go test ./internal/agent/run -run TestSkillDiscoveryAndReferencePaging.
// Related: internal/tools/local/catalog/skills.go, internal/tools/local/skills.go, internal/skills/resources.go.
package run

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func skillDeliveryTools(t *testing.T) (*local.Executor, string, string) {
	t.Helper()
	project, home := t.TempDir(), t.TempDir()
	tools, err := local.NewExecutor(project, home, filepath.Join(home, ".meca"), func(s string) string { return s }, local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tools.Close(); err != nil {
			t.Error(err)
		}
	})
	return tools, project, home
}

func TestSkillDiscoveryAndReferencePaging(t *testing.T) {
	tools, project, _ := skillDeliveryTools(t)
	dir := filepath.Join(project, ".agents", "skills", "guide")
	if err := os.MkdirAll(filepath.Join(dir, "references"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: guide\ndescription: Inspect reference guidance\n---\nRead references/guide.txt before work."), 0600); err != nil {
		t.Fatal(err)
	}
	original := "First reference." + strings.Repeat("x", 64<<10) + "Remaining guidance."
	if err := os.WriteFile(filepath.Join(dir, "references", "guide.txt"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`
		const page = await tools.skill({action:"search"});
		const [hit] = (await tools.skill({action:"search",query:"INSPECT"})).items;
		if (hit.id !== "project:guide" || hit.path !== "SKILL.md") throw Error("missing search result");
		if (page.items[0].title !== "guide") throw Error("missing skill");
		const [doc, files] = await Promise.all([
			tools.skill({action:"load",id:` + strconv.Quote(dir) + `}), tools.list(),
			tools.write("note","saved"), tools.shell("printf checked")
		]);
		if (!doc.content.includes("before work") || !Array.isArray(files.items)) throw Error("invalid read contract");
		console.log(doc.name);
		const path = "references/guide.txt";
  let part=await tools.skill({action:"read",id:doc.id,path});
  if(!part.next_cursor)throw Error("reference should span pages");
  let text=part.content;
  while(part.next_cursor){part=await part.next();text+=part.content}
 return {doc, text, status:files.status};
	`), "done"}}
	r := fixture(g, &executor{}, &journal{})
	r.Tools, r.ProjectRoot = tools, project
	var reported bool
	result, err := r.Run(t.Context(), "Review the available reference guidance", func(e runrecord.Event) error {
		if e.Skill != nil {
			reported = true
			if strings.Contains(e.Text, "Read references/guide.txt before work.") {
				t.Fatal("instruction leaked into notification")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reported || result.Status != runrecord.Answered || result.HadToolFailure || len(g.requests) != 2 {
		t.Fatal("incomplete skill workflow", result.Status, latestCodeOutput(g.requests[len(g.requests)-1]))
	}
	report := latestCodeOutput(g.requests[1])
	if strings.Count(report, "Read references/guide.txt before work.") != 1 || !strings.Contains(report, "Remaining guidance.") || !strings.Contains(report, `"stdout":"guide\n"`) {
		t.Fatal("skill or reference omitted or duplicated", report)
	}
	if data, err := os.ReadFile(filepath.Join(project, "note")); err != nil || string(data) != "saved" {
		t.Fatal("submitted write did not finish", err)
	}
}
