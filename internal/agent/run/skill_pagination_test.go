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
		const {value: page} = await tools.skill({action:"search"});
		const {value: matches} = await tools.skill({action:"search",query:"INSPECT"});
        const [hit] = matches.entries;
		if (hit.id !== "project:guide" || hit.path !== "SKILL.md") throw Error("missing search result");
		if (page.entries[0].title !== "guide") throw Error("missing skill");
		const [{value: doc}, {status, value: files}] = await Promise.all([
			tools.skill({action:"load",id:` + strconv.Quote(dir) + `}), tools.io({action:"list"}),
			tools.io({action:"write",path:"note",content:"saved"}), tools.command({action:"run",command:"printf checked"})
		]);
		if ("text" in doc || !doc.id || doc.name!=="guide" || !Array.isArray(files.entries)) throw Error("invalid read contract");
		console.log(doc.name);
		const path = "references/guide.txt";
        const reference = await tools.skill({action:"read", id:doc.id, path});
        let complete = false;
        for await (const line of reference) complete = line.endsWith("Remaining guidance.");
        return {doc, complete, status};
	`), codeCall(`
        const {value}=await tools.skill({action:"load",id:` + strconv.Quote(dir) + `});
        return value;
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
	if !reported || result.Status != runrecord.Answered || result.HadToolFailure || len(g.requests) != 3 {
		t.Fatal("incomplete skill workflow", result.Status, latestCodeOutput(g.requests[len(g.requests)-1]))
	}
	for _, request := range g.requests[1:] {
		var count int
		for _, m := range request.Messages {
			count += strings.Count(m.Content, "Read references/guide.txt before work.")
			if strings.Contains(m.Content, "First reference.") || strings.Contains(m.Content, "Remaining guidance.") {
				t.Fatal("unselected reference leaked into context")
			}
		}
		if count != 1 || strings.Contains(latestCodeOutput(request), "Read references/guide.txt before work.") {
			t.Fatalf("expected one active guide outside the script result, got %d", count)
		}
	}
	report := latestCodeOutput(g.requests[1])
	if !strings.Contains(report, `"complete":true`) || !strings.Contains(report, `"stdout":"guide\n"`) {
		t.Fatal("missing reference result", report)
	}
	if data, err := os.ReadFile(filepath.Join(project, "note")); err != nil || string(data) != "saved" {
		t.Fatal("submitted write did not finish", err)
	}
}
