// Purpose: Verify real command outcomes reach model context and observation reports without losing failure facts.
// Pattern: Runtime and process integration test.
// Usage: go test ./internal/agent/run -run TestCommandExitReachesModel.
// Related: internal/agent/run/codemode.go, internal/tools/local/command.go, internal/diagnostics/fault/tool.go.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/testfs"
)

func TestCommandExitReachesModel(t *testing.T) {
	r := batchRunner(t, nil)
	g := &generator{replies: []string{codeCall(`
        const response = await tools.command({action:"run",command:` + shellLiteral("printf progress; printf 'missing dependency' >&2; exit 7",
		"[Console]::Write('progress'); [Console]::Error.Write('missing dependency'); exit 7") + `});
        const {status, value} = response;
        if ("stdout" in response || "stderr" in response) throw Error("stream outside value");
        if(value.exitCode!==7 || value.stdout!=="progress" || value.stderr!=="missing dependency") throw Error("lost output");
        return {status, value};
    `), "Check the dependency"}}
	r.Generator = g
	var log bytes.Buffer
	sink, err := diagnostics.New(diagnostics.Options{Writer: &log, Level: slog.LevelDebug, Redact: r.Redact})
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Run(diagnostics.WithSink(t.Context(), sink), "run check", emit)
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "missing dependency") || !strings.Contains(log.String(), "process_nonzero") {
		t.Fatal("command diagnostics lost exit status or included its body")
	}
	if err != nil || result.HadToolFailure || len(g.requests) != 2 {
		t.Fatalf("command did not resolve normally: %+v %v", result, err)
	}
	for _, message := range g.requests[1].Messages {
		if message.Role == "tool" && strings.Contains(message.Content, "missing dependency") && strings.Contains(message.Content, `"exitCode":7`) {
			return
		}
	}
	t.Fatal("command outcome omitted from context")
}

func TestTypeScriptReusesOneStringForFileAndStdin(t *testing.T) {
	r := batchRunner(t, nil)
	root := r.project
	source := "한글 ``bool`` ${name} \\n '\"$HOME\"'\\path\nsecond line"
	literal, _ := json.Marshal(source)
	command := testfs.Shell("cat", "[Console]::Write([Console]::In.ReadToEnd())")
	code := "const text: string = " + string(literal) + `;
		await tools.io({action:"write",path:"literal.txt",content: text});
		const {status, value} = await tools.command({action:"run",command:"` + command + `",stdin:text});
		if (value.stdout !== text || value.exitCode !== 0) throw Error("stdin changed");
		return {status, value};`
	r.Generator = &generator{replies: []string{codeCall(code), "Done"}}
	result, err := r.Run(t.Context(), "write and echo", emit)
	if err != nil || result.HadToolFailure || len(result.Facts.Commands) != 1 || result.Facts.Commands[0].Command != command {
		t.Fatalf("content delivery: %+v %v", result, err)
	}
	got, err := os.ReadFile(filepath.Join(root, "literal.txt"))
	if err != nil || string(got) != source {
		t.Fatal(string(got), err)
	}
}

func TestNoMatchSearchFinishesWithoutCorrectionOrRetry(t *testing.T) {
	r := batchRunner(t, nil)
	root := r.project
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
	r := batchRunner(t, nil)
	g := &generator{replies: []string{codeCall(`
        const {value: job} = await tools.command({action:"run",command:"sleep 600",mode:"background"});
        const {value: current} = await tools.command({action:"status", id:job.id});
        const {value: listed} = await tools.command({action:"list"});
        const {value: stopped} = await tools.command({action:"stop", id:job.id});
        return {active: current.exitCode === undefined && Object.hasOwn(listed,current.id), stopped: stopped.state};`), "Done"}}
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

func TestCommandOutcomeKeepsDistinctInput(t *testing.T) {
	r := batchRunner(t, nil)
	g := &generator{replies: []string{
		codeCall(`const {value}=await tools.command({action:"run",command:` + shellLiteral("sh", "& ([scriptblock]::Create([Console]::In.ReadToEnd()))") + `,stdin:"echo failed-case; exit 1"});return value.stdout`),
		codeCall(`const {value}=await tools.command({action:"run",command:` + shellLiteral("sh", "& ([scriptblock]::Create([Console]::In.ReadToEnd()))") + `,stdin:"echo passing-case"});return value.stdout`),
		"Done",
	}}
	r.Generator = g
	result, err := r.Run(t.Context(), "Try both inputs.", emit)
	if err != nil || result.HadToolFailure || len(g.requests) != 3 {
		t.Fatal(err, result.Status)
	}
	var text strings.Builder
	for _, m := range g.requests[2].Messages {
		if m.Role == "tool" {
			text.WriteString(m.Content)
		}
	}
	if !strings.Contains(text.String(), "failed-case") || !strings.Contains(text.String(), "passing-case") {
		t.Fatal(text.String())
	}
}

// The process finishes while the model is preparing a wait for its ID.
func TestBackgroundCompletionAndWaitShareOneObservation(t *testing.T) {
	r := historyRunner(t)
	project := r.ProjectRoot
	payload := strings.Repeat("fresh evidence ", 150)
	if err := os.WriteFile(filepath.Join(project, "sample"), []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{codeCall(`const {value}=await tools.command({action:"run",command:` + shellLiteral(
		"while [ ! -e ready ]; do sleep 0.01; done; cat sample",
		"while (!(Test-Path ready)) { Start-Sleep -Milliseconds 10 }; [Console]::Write((Get-Content -Raw sample))",
	) + `,mode:"background"});return value.id`), "", "done"}}
	collected := make(chan struct{})
	r.Generator = modeltest.Generator(func(ctx context.Context, req modelapi.Request, emit func(modelapi.Event) error) error {
		if len(g.requests) == 1 {
			var job struct{ Result string }
			if err := json.Unmarshal([]byte(latestCodeOutput(req)), &job); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(project, "ready"), nil, 0600); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-collected:
			}
			g.replies[1] = codeCall(`const response=await tools.command({action:"wait",id:"` + job.Result + `"});
                if ("stdout" in response || "stderr" in response) throw Error("stream outside value");
                return response.value.stdout`)
		}
		return g.Generate(ctx, req, emit)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	result, err := r.Run(ctx, "run and collect", func(e runrecord.Event) error {
		if e.Kind == "command_finished" {
			close(collected)
		}
		return nil
	})
	if err != nil || result.HadToolFailure || len(g.requests) != 3 {
		t.Fatal(result.Status, err, len(g.requests))
	}
	copies := 0
	for _, m := range g.requests[2].Messages {
		if strings.Contains(m.Content, payload) {
			copies++
		}
	}
	if copies != 1 || !strings.Contains(latestCodeOutput(g.requests[2]), payload) {
		t.Fatalf("got %d copies of command output", copies)
	}
}
