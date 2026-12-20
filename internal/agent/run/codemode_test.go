// Purpose: Verify code orchestration preserves preparation and durable execution boundaries.
// Pattern: Scripted model integration with observed host effects.
// Usage: go test ./internal/agent/run -run TestCode.
// Related: internal/agent/run/codemode.go, internal/agent/run/code_dispatch.go.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/config/credentials"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func codeCall(code string) string {
	body, _ := json.Marshal(map[string]string{"code": code})
	call, _ := json.Marshal(toolapi.Call{ID: "code", Name: "codemode", Arguments: body})
	return "native:" + string(call)
}

func TestCodeComposesToolsAndRetainsOriginalsOutsideModelContext(t *testing.T) {
	g := &generator{replies: []string{codeCall(`const r = await tools.inspect_fixture({path:"a"}); await tools.write("b",(r as {selected:string}).selected); return {written:"b"};`), "Done"}}
	e := &executor{outcomes: []toolapi.Result{{Content: json.RawMessage(`{"selected":"chosen","unneeded":"private-large-intermediate"}`)}}}
	j := &journal{}
	r := fixture(g, e, j)
	if _, err := r.Run(t.Context(), "compose", emit); err != nil {
		t.Fatal(err)
	}
	if e.executed != 2 || len(g.requests) != 2 {
		t.Fatalf("effects=%d decisions=%d", e.executed, len(g.requests))
	}
	if len(g.requests[0].Tools) != 1 || g.requests[0].Tools[0].Name != "codemode" {
		t.Fatalf("tools=%+v", g.requests[0].Tools)
	}
	for _, m := range g.requests[1].Messages {
		if strings.Contains(m.Content, "private-large-intermediate") {
			t.Fatal("intermediate result entered model context")
		}
		if m.Role == "tool" && m.ToolName != "codemode" {
			t.Fatalf("unpaired inner tool message: %+v", m)
		}
	}
	found := false
	for _, event := range j.events {
		if event.Kind == "tool_succeeded" && event.Call != nil && event.Call.Name == "inspect_fixture" {
			found = strings.Contains(string(event.Output), "private-large-intermediate") && event.Call.ParentExecutionID != ""
		}
	}
	if !found {
		t.Fatal("original nested result was not recorded")
	}
}

func TestCodeExceptionPreservesReceiptAndDiscardsLocals(t *testing.T) {
	g := &generator{replies: []string{
		codeCall(`const previous = await tools.inspect_fixture({path:"a"}); throw Error("stopped");`),
		codeCall(`await tools.write("b", String(previous));`),
		"Stopped without writing.",
	}}
	e := &executor{outcomes: []toolapi.Result{{Summary: "Reserved by Hana (work #7)", Content: json.RawMessage(`{"private":"raw intermediate"}`)}}}
	r := fixture(g, e, &journal{})
	result, err := r.Run(t.Context(), "inspect", emit)
	if err != nil || !result.HadToolFailure || e.executed != 1 || len(g.requests) != 3 {
		t.Fatalf("result=%+v executed=%d err=%v", result, e.executed, err)
	}
	receipt := latestCodeOutput(g.requests[1])
	if !strings.Contains(receipt, "work #7") || strings.Contains(receipt, "raw intermediate") || !strings.Contains(latestCodeOutput(g.requests[2]), "ReferenceError") {
		t.Fatal("exception lost the receipt, exposed a raw value or leaked a variable")
	}
}

func TestCodeStopsAfterUncertainResultCommit(t *testing.T) {
	g := &generator{replies: []string{codeCall(`await tools.write("a","x"); await tools.write("b","y");`)}}
	e, j := &executor{}, &journal{failKind: "tool_succeeded"}
	r := fixture(g, e, j)
	_, err := r.Run(t.Context(), "write", emit)
	if !errors.Is(err, errRuntimeRecord) || e.executed != 1 {
		t.Fatalf("effects=%d err=%v", e.executed, err)
	}
}

func TestCodeSyntaxFailureCanBeCorrectedWithoutEffects(t *testing.T) {
	g := &generator{}
	for i := range repeatLimit {
		g.replies = append(g.replies, codeCall(fmt.Sprintf("await Promise.all([tools.inspect_fixture({path:`file%d`}));", i)))
	}
	g.replies = append(g.replies, codeCall(`return await tools.inspect_fixture({path:"a"});`), "Done")
	e, j := &executor{}, &journal{}
	r := fixture(g, e, j)
	result, err := r.Run(t.Context(), "read", emit)
	if err != nil || result.Status != runrecord.Answered || e.executed != 1 {
		t.Fatalf("%+v effects=%d err=%v", result, e.executed, err)
	}
	if len(g.requests) != len(g.replies) || !strings.Contains(latestCodeOutput(g.requests[1]), "TS1005") {
		t.Fatal("distinct scripts with a shared syntax diagnostic did not reach recovery")
	}
}

func TestCodeMissingToolPrefixCanBeCorrectedWithoutRepeatingWrites(t *testing.T) {
	g := &generator{replies: []string{
		codeCall(`await tools.write("a","one"); return await inspect_fixture({path:"a"});`),
		codeCall(`await tools.write("a","one"); return await tools.inspect_fixture({path:"a"});`),
		"Done",
	}}
	e := &executor{}
	r := fixture(g, e, &journal{})
	result, err := r.Run(t.Context(), "write and inspect", emit)
	if err != nil || result.Status != runrecord.Answered || len(g.requests) < 2 || len(e.calls) != 2 ||
		e.calls[0].Name != "write_file" || e.calls[1].Name != "inspect_fixture" {
		t.Fatalf("calls=%v err=%v", e.calls, err)
	}
	for _, message := range g.requests[1].Messages {
		if message.Role == "tool" && strings.Contains(message.Content, "ReferenceError") && strings.Contains(message.Content, "tools.inspect_fixture(") {
			return
		}
	}
	t.Fatal("the model did not receive the callable path for the missing identifier")
}

func TestCodeDepartureCanResumeAfterNewTeamFeedback(t *testing.T) {
	g, e := &generator{}, &executor{}
	leave := codeCall(`return await tools.team({action:"leave",message:"Finished"})`)
	// Peers can publish fresh feedback before each attempt to leave a busy team.
	for range 8 {
		g.replies = append(g.replies, leave)
		e.outcomes = append(e.outcomes, toolapi.Result{Failed: true, Failure: &faults.Failure{Code: diag.TeamFeedbackPending}})
	}
	g.replies = append(g.replies, leave, "Reported")
	r := fixture(g, e, &journal{})
	message := toolapi.Parameter{Name: "message", Kind: toolapi.Text, Required: true, MaxBytes: 2048}
	r.Tools = catalogTools{e, []toolapi.Definition{{Name: "leave_team", Native: true, ResultType: "unknown", Parameters: []toolapi.Parameter{message}}}}
	result, err := r.Run(t.Context(), "Report the contribution", emit)
	if err != nil || result.Status != runrecord.Answered || len(e.outcomes) != 0 {
		t.Fatalf("feedback blocked the final report: %+v %v", result, err)
	}
}

func TestCodeCannotPersistOrExecuteSynthesizedCredential(t *testing.T) {
	vault := &credentials.Vault{}
	vault.Remember("provider-secret")
	g := &generator{replies: []string{codeCall(`try { await tools.write("a",["provider","secret"].join("-")); } catch {} return true;`)}}
	e, j := &executor{}, &journal{}
	r := fixture(g, e, j)
	r.Redact = vault.Redact
	if _, err := r.Run(t.Context(), "write", emit); err == nil || e.prepared != 0 {
		t.Fatalf("protected call reached preparation: %d %v", e.prepared, err)
	}
	body, _ := json.Marshal(struct {
		Messages any
		Events   any
	}{j.messages, j.events})
	if strings.Contains(string(body), "provider-secret") {
		t.Fatal("synthesized credential reached the journal")
	}
	g.replies = []string{codeCall(`console.error(["provider","secret"].join("-")); return {value:["provider","secret"].join("-")};`), "Done"}
	g.requests = nil
	if _, err := r.Run(t.Context(), "return", emit); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(struct {
		Messages any
		Events   any
	}{j.messages, j.events})
	if strings.Contains(string(body), "provider-secret") {
		t.Fatal("code return leaked a protected credential")
	}
}

func TestCodeCanUseSkillResultsWhilePreservingModelGuidance(t *testing.T) {
	doc := instruction.Document{Metadata: instruction.Metadata{ID: "project:guide", Name: "guide", Source: "project", Description: "Instructions"}, Revision: strings.Repeat("a", 64), Body: "Review the new guidance."}
	body, _ := json.Marshal(doc)
	ref := &instruction.ReferenceRead{ID: doc.ID, Path: "rules.md", Revision: "revision"}
	g := &generator{replies: []string{codeCall(`
		const [doc, , ref] = await Promise.all([tools.inspect_fixture({path:"guide"}), tools.write("a","submitted"), tools.inspect_fixture({path:"rules.md"})]);
		return [(doc as {name:string}).name, ref];
	`), "Read the new guidance"}}
	e, j := &executor{outcomes: []toolapi.Result{
		{Content: body, Skill: &doc},
		{Content: json.RawMessage(`{"ok":true}`)},
		{Content: json.RawMessage(`{"text":"Review the reference.\u003c"}`), SkillFile: ref},
	}}, &journal{}
	result, err := fixture(g, e, j).Run(t.Context(), "read instructions", emit)
	if err != nil || result.HadToolFailure || e.executed != 3 || callText(e.calls[1], "path") != "a" {
		t.Fatalf("effects=%d result=%+v err=%v", e.executed, result, err)
	}
	report := latestCodeOutput(g.requests[1])
	if !strings.Contains(report, `"result":["guide",`) || strings.Count(report, doc.Body) != 1 || strings.Count(report, "Review the reference.") != 1 {
		t.Fatal("the return value and skill instructions should reach the next decision once", report)
	}
}

type deniedCodeTools struct{ *executor }

func (e deniedCodeTools) Prepare(ctx context.Context, scope policy.Scope, call toolapi.Call) (toolapi.Execution, error) {
	if call.Name == "inspect_fixture" {
		return nil, faults.New(diag.PermissionDenied, diag.CodeUnknownTool, call.Name)
	}
	return e.executor.Prepare(ctx, scope, call)
}

func TestCodeCannotCatchAPolicyDenialAndContinueEffects(t *testing.T) {
	g := &generator{replies: []string{codeCall(`try { await tools.inspect_fixture({path:"blocked"}); } catch {} await tools.write("a","not allowed");`)}}
	e, j := &executor{}, &journal{}
	r := fixture(g, e, j)
	r.Tools = deniedCodeTools{e}
	_, err := r.Run(t.Context(), "inspect", emit)
	if err == nil || e.prepared != 0 || e.executed != 0 {
		t.Fatalf("prepared=%d effects=%d err=%v", e.prepared, e.executed, err)
	}
}

type canceledCodeJournal struct {
	*journal
	cancel context.CancelFunc
}

func (j *canceledCodeJournal) Commit(ctx context.Context, session string, entries []runrecord.Entry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := j.journal.Commit(ctx, session, entries); err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Message != nil && len(entry.Message.Calls) > 0 {
			j.cancel()
		}
	}
	return nil
}

func TestCodeCancellationBeforeStartupStillRecordsItsOutcome(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := &generator{replies: []string{codeCall(`await tools.write("a","must not run");`)}}
	e, j := &executor{}, &journal{}
	r := fixture(g, e, j)
	r.Journal = &canceledCodeJournal{journal: j, cancel: cancel}
	_, err := r.Run(ctx, "write", emit)
	if !errors.Is(err, context.Canceled) || e.executed != 0 {
		t.Fatalf("effects=%d err=%v", e.executed, err)
	}
	for _, message := range j.messages {
		if message.Role == "tool" && message.ToolName == "codemode" && strings.Contains(message.Content, `"status":"not_executed"`) {
			return
		}
	}
	t.Fatal("accepted code call lost its canceled outcome")
}

func TestCodeRespectsTheConfiguredArgumentLimit(t *testing.T) {
	g := &generator{replies: []string{codeCall(`return "` + strings.Repeat("x", 2048) + `";`), "The request was too large"}}
	e, j := &executor{}, &journal{}
	r := fixture(g, e, j)
	r.Limits = DefaultLimits()
	r.Limits.MaxArgumentBytes = 1024
	result, err := r.Run(t.Context(), "run", emit)
	if err != nil || !result.HadToolFailure || e.prepared != 0 {
		t.Fatalf("%+v prepared=%d err=%v", result, e.prepared, err)
	}
	for _, event := range j.events {
		if event.Kind == "tool_started" {
			t.Fatal("oversized code started execution")
		}
	}
}
