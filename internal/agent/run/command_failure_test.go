// Purpose: Verify real command outcomes reach model context and observation reports without losing failure facts.
// Pattern: Runtime and process integration test.
// Usage: go test ./internal/agent/run -run TestCommandExitReachesModel.
// Related: internal/agent/run/codemode.go, internal/tools/local/command.go, internal/diagnostics/fault/tool.go.
package run

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func TestCommandExitReachesModel(t *testing.T) {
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
	g := &generator{replies: []string{codeCall(`
        const r = await tools.shell("printf progress; printf 'missing dependency' >&2; exit 7");
        if(r.exit_code!==7 || r.stdout!=="progress" || r.stderr!=="missing dependency") throw Error("lost output");
        return r;
    `), "Check the dependency"}}
	r := fixture(g, &executor{}, &journal{})
	r.Tools = tools
	r.Scope = policy.System
	result, err := r.Run(t.Context(), "run check", emit)
	if err != nil || result.HadToolFailure || len(g.requests) != 2 {
		t.Fatalf("command did not resolve normally: %+v %v", result, err)
	}
	for _, message := range g.requests[1].Messages {
		if message.Role == "tool" && strings.Contains(message.Content, "missing dependency") && strings.Contains(message.Content, `"exit_code":7`) {
			return
		}
	}
	t.Fatal("command outcome omitted from context")
}

func TestTypeScriptReusesOneStringForFileAndStdin(t *testing.T) {
	r, _, root, _, _ := realBatchRunner(t, nil)
	source := "한글 ``bool`` ${name} \\n '\"$HOME\"'\\path\nsecond line"
	literal, _ := json.Marshal(source)
	code := "const text: string = " + string(literal) + `;
		await tools.write("literal.txt", text);
		const result = await tools.shell("cat", {stdin:text});
		if (result.stdout !== text || result.exit_code !== 0) throw Error("stdin changed");
		return result;`
	r.Generator = &generator{replies: []string{codeCall(code), "Done"}}
	result, err := r.Run(t.Context(), "write and echo", emit)
	if err != nil || result.HadToolFailure || len(result.Facts.Commands) != 1 || result.Facts.Commands[0].Command != "cat" {
		t.Fatalf("content delivery: %+v %v", result, err)
	}
	got, err := os.ReadFile(filepath.Join(root, "literal.txt"))
	if err != nil || string(got) != source {
		t.Fatal(string(got), err)
	}
}

func TestNoMatchSearchFinishesWithoutCorrectionOrRetry(t *testing.T) {
	r, _, root, _, _ := realBatchRunner(t, nil)
	if err := os.WriteFile(filepath.Join(root, "app.txt"), []byte("done\n"), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{nativeCall("execute_command", map[string]any{"command": "grep TODO app.txt"}), "No TODO matches were found; grep exited with code 1."}}
	r.Generator = g
	result, err := r.Run(context.Background(), "Search app.txt for TODO and report whether it occurs", emit)
	if err != nil || result.Status != runrecord.Answered || len(g.requests) != 2 {
		t.Fatalf("unnecessary recovery: %+v %v calls=%d", result, err, len(g.requests))
	}
	if len(result.Facts.Commands) != 1 || result.Facts.Commands[0].ExitCode == nil || *result.Facts.Commands[0].ExitCode != 1 || result.HadToolFailure {
		t.Fatalf("observation overwrote command failure facts: %+v", result)
	}
}

func TestBackgroundCommandControl(t *testing.T) {
	r, _, _, _, _ := realBatchRunner(t, nil)
	g := &generator{replies: []string{codeCall(`
        const job = await tools.shell("while :; do sleep 1; done", {background:true});
        const current = await tools.command({action:"status", id:job.id});
        const listed = await tools.command({action:"list"});
        const stopped = await tools.command({action:"stop", id:job.id});
        return {active: current.exit_code === undefined && listed.items.some(x => x.id === current.id), stopped: stopped.status};`), "Done"}}
	r.Generator = g
	result, err := r.Run(t.Context(), "Start, inspect and stop a background command", emit)
	if err != nil || len(g.requests) != 2 || result.Status != runrecord.Answered {
		t.Fatalf("background control: %v %+v", err, result)
	}
	body := latestCodeOutput(g.requests[1])
	if !strings.Contains(body, `"active":true`) || !strings.Contains(body, `"stopped":"interrupted"`) {
		t.Fatal(body)
	}
}
