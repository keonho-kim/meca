// Purpose: Verify automatic batches keep small siblings and recoverable originals.
// Pattern: Scripted decisions over committed file observations.
// Usage: go test ./internal/agent/run -run TestCodeFallbackBatch
// Related: internal/agent/run/code_fallback.go, internal/agent/run/code_recovery_test.go.
package run

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func TestCodeFallbackBatch(t *testing.T) {
	r := historyRunner(t)
	root := r.ProjectRoot
	for name, text := range map[string]string{
		"a": strings.Repeat("a", 10<<10) + "original" + strings.Repeat("a", 10<<10),
		"b": "small finding",
		"c": strings.Repeat("c", 16<<10),
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const readFiles = `for (const path of ["a","b","a","c"]) await tools.io({action:"read",path});`
	body := r.codeResult(t, "inspect", readFiles)
	var result struct {
		Fallback struct{ Outputs []codeObservation }
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	outputs := result.Fallback.Outputs
	if len(body) < 36<<10 || len(outputs) != 3 || !strings.Contains(string(outputs[1].Value), "small finding") ||
		!strings.Contains(body, "original") || outputs[0].Saved == "" || outputs[2].Saved == "" {
		t.Fatalf("lost a finding or its recovery expression in %d bytes: %.160s", len(body), body)
	}
	// Under pressure, preserve the small finding between two recoverable originals.
	r.script.budget = &model.InputBudget{Window: 32768, InputTokens: 24576, OutputTokens: 4096}
	reduced := r.codeResult(t, "inspect in limited context", readFiles)
	r.script.budget = nil
	if len(reduced) >= len(body) || !strings.Contains(reduced, "small finding") {
		t.Fatal("small result was lost or large originals repeated", len(body), len(reduced))
	}
	if err := os.Remove(filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	recovered := r.codeResult(t, "recover", `const {value}=`+outputs[0].Saved+`; return value.text!.slice(10240,10248);`)
	if !strings.Contains(recovered, `"result":"original"`) {
		t.Fatal("missing original")
	}
}

// A live receipt is a tool result. Archived receipts appear one per line.
func savedResults(req model.Request) []string {
	var refs []string
	for _, m := range req.Messages {
		for line := range strings.SplitSeq(m.Content, "\n") {
			var receipt struct {
				Restore string `json:"saved_result"`
			}
			if json.Unmarshal([]byte(line), &receipt) == nil && receipt.Restore != "" {
				refs = append(refs, receipt.Restore)
			}
		}
	}
	return refs
}

func TestConsumedLogsRemainRecoverable(t *testing.T) {
	r := historyRunner(t)
	root := r.ProjectRoot
	log := strings.Repeat("line-", 160)
	if err := os.WriteFile(filepath.Join(root, "log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	g := &generator{replies: []string{
		codeCall(`await tools.command({action:"run",command:` + shellLiteral("cat log", "[Console]::Write((Get-Content -Raw log))") + `})`),
		codeCall(`console.log("trace-".repeat(160)); return "decision"`),
		codeCall(`return 1`), "done",
	}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "review", emit); err != nil {
		t.Fatal(err)
	}
	trace := strings.Repeat("trace-", 160)
	if !strings.Contains(latestCodeOutput(g.requests[1]), log) || !strings.Contains(latestCodeOutput(g.requests[2]), trace) {
		t.Fatal("lost first delivery")
	}
	var command struct {
		Refs  []string `json:"saved_outputs"`
		Exits []int    `json:"exit_codes"`
	}
	last := g.requests[3]
	refs := savedResults(last)
	for _, m := range last.Messages {
		if m.Role == "tool" {
			if err := json.Unmarshal([]byte(m.Content), &command); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if len(command.Refs) != 1 || len(command.Exits) != 1 || command.Exits[0] != 0 || len(refs) != 1 ||
		containsPage(last.Messages, log) || containsPage(last.Messages, trace) || !containsPage(last.Messages, "decision") {
		t.Fatal("lost a finding or repeated a consumed log")
	}
	if err := os.Remove(filepath.Join(root, "log")); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall("return [("+command.Refs[0]+").value.stdout, ("+refs[0]+").value.console]"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if body := latestCodeOutput(g.requests[5]); !strings.Contains(body, log) || !strings.Contains(body, trace) {
		t.Fatal("lost original logs")
	}
}

func TestFreshReadReusesOnlyTheSameVisibleRange(t *testing.T) {
	r := historyRunner(t)
	root := r.ProjectRoot
	line := strings.Repeat("조각", 300)
	if err := os.WriteFile(filepath.Join(root, "chapter"), []byte(line+"\n"+line+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	read := codeCall(`const {value}=await tools.io({action:"read",path:"chapter",startLine:1,endLine:1});return value.text`)
	g := &generator{replies: []string{
		read, read,
		codeCall(`const {value}=await tools.io({action:"read",path:"chapter",startLine:2,endLine:2});return value.text`),
		codeCall(`const {value}=await tools.io({action:"read",path:"chapter",startLine:2,endLine:2});return "new:"+value.text.split("\n").findLast(line=>line.length>0)`),
		"done",
	}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "read", emit); err != nil {
		t.Fatal(err)
	}
	first := latestCodeOutput(g.requests[1])
	repeated := latestCodeOutput(g.requests[2])
	if !strings.Contains(first, line) || !strings.Contains(repeated, "same_read_as") || strings.Contains(repeated, line) {
		t.Fatalf("read sizes %d -> %d: %.130s", len(first), len(repeated), repeated)
	}
	if !strings.Contains(latestCodeOutput(g.requests[3]), line) || !strings.Contains(latestCodeOutput(g.requests[4]), "new:"+line) {
		t.Fatal("new range or computed value lost")
	}
	refs := savedResults(g.requests[2])
	if len(refs) != 1 {
		t.Fatalf("expected a receipt for the duplicate read, got %v", refs)
	}
	g.replies = append(g.replies, codeCall("const {value}="+refs[0]+";return value.result"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[6]), line) {
		t.Fatal("rechecked original not found")
	}
}

func TestRecalledResultsStayTogetherForComparison(t *testing.T) {
	r := historyRunner(t)
	g := &generator{replies: []string{
		codeCall(`return "before".repeat(800)+"x".repeat(600)`),
		codeCall(`return "after".repeat(800)+"x".repeat(600)`),
		codeCall("return 1"), "done",
	}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "record", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[1]), strings.Repeat("before", 800)) {
		t.Fatal("first delivery lost the computed result")
	}
	reads := savedResults(g.requests[3])
	if len(reads) != 2 {
		t.Fatalf("expected two saved calculations, got %d", len(reads))
	}
	original := codeCall("const {value}=" + reads[0] + "; return value.result")
	g.replies = append(g.replies, original, codeCall("return ("+reads[1]+").value.result"), original,
		codeCall("return String(("+reads[0]+").value.result).slice(-600)"),
		codeCall("return String(("+reads[1]+").value.result).slice(-600)"), "done")
	if _, err := r.Run(t.Context(), "compare", emit); err != nil {
		t.Fatal(err)
	}
	for _, req := range g.requests[6:] {
		var before, after int
		for _, m := range req.Messages {
			before += strings.Count(m.Content, strings.Repeat("before", 800))
			after += strings.Count(m.Content, strings.Repeat("after", 800))
		}
		if before != 1 || after != 1 {
			t.Fatalf("expected one visible copy of each selection, got %d and %d", before, after)
		}
	}
	for _, req := range g.requests[len(g.requests)-2:] {
		if !strings.Contains(latestCodeOutput(req), strings.Repeat("x", 600)) {
			t.Fatal("a new selection or a distinct source was folded into an earlier read")
		}
	}
}

func TestRegroupedReadsUseVisibleSelections(t *testing.T) {
	r := historyRunner(t)
	root := r.ProjectRoot
	for _, path := range []string{"a", "b", "c"} {
		text := strings.Repeat(path, 1200) + "\n"
		if err := os.WriteFile(filepath.Join(root, path), []byte(text+text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(paths, line string) string {
		return codeCall(`return await Promise.all([` + paths + `].map(async path=>{
 const {value}=await tools.io({action:"read",path,startLine:` + line + `,endLine:` + line + `});return value.text}))
 `)
	}
	g := &generator{replies: []string{read(`"a","b"`, "1"), read(`"b","c"`, "1"), read(`"c","a"`, "1"), read(`"c","a"`, "2"), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "compare", emit); err != nil {
		t.Fatal(err)
	}
	var partial struct {
		Same    []*string         `json:"same_items_in"`
		New     map[string]string `json:"new_items"`
		Sources []string
	}
	body := latestCodeOutput(g.requests[2])
	if json.Unmarshal([]byte(body), &partial) != nil || len(partial.Same) != 2 || partial.Same[0] == nil || partial.Same[1] != nil || len(partial.New) != 1 || !strings.Contains(partial.New["1"], strings.Repeat("c", 1200)) || strings.Contains(body, strings.Repeat("b", 1200)) || len(partial.Sources) != 2 {
		t.Fatalf("missing partial batch or provenance: %.150s", body)
	}
	if got := latestCodeOutput(g.requests[3]); !strings.Contains(got, "same_items_in") || !strings.Contains(got, "saved_result") {
		t.Fatalf("missed duplicate selection: %.120s", got)
	}
	if got := latestCodeOutput(g.requests[4]); !strings.Contains(got, strings.Repeat("a", 1200)) {
		t.Fatal("equal text from a new range must remain visible")
	}
	if err := os.Remove(filepath.Join(root, "c")); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`const {value}=await tools.history({action:"read",ref:"`+partial.Sources[1]+`"});return value.text?.slice(0,4)`), "done")
	if _, err := r.Run(t.Context(), "retrieve just the new file", emit); err != nil {
		t.Fatal(err)
	}
	if got := latestCodeOutput(g.requests[6]); !strings.Contains(got, `"result":"cccc"`) {
		t.Fatalf("lost individual saved source: %.140s", got)
	}
}
