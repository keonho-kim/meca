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
)

func TestCodeFallbackBatch(t *testing.T) {
	r, root, _, _ := historyRunner(t)
	for name, text := range map[string]string{
		"a": strings.Repeat("a", 10<<10) + "original" + strings.Repeat("a", 10<<10),
		"b": "small finding",
		"c": strings.Repeat("c", 16<<10),
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	g := &generator{replies: []string{codeCall(`for (const path of ["a","b","a","c"]) await tools.io({action:"read",path});`), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "inspect", emit); err != nil {
		t.Fatal(err)
	}
	body := latestCodeOutput(g.requests[1])
	var result struct {
		Fallback struct{ Outputs []codeObservation }
	}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	outputs := result.Fallback.Outputs
	if len(body) > inlineOutputBytes || len(outputs) != 3 || !strings.Contains(string(outputs[1].Value), "small finding") ||
		strings.Contains(body, "original") || outputs[0].Saved == "" || outputs[2].Saved == "" {
		t.Fatalf("lost a finding or its recovery expression in %d bytes: %.160s", len(body), body)
	}
	if err := os.Remove(filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall(`const {value}=`+outputs[0].Saved+`; return value.text!.slice(10240,10248);`), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[3]), `"result":"original"`) {
		t.Fatal("missing original")
	}
}

func TestConsumedCalculationRestoresItsOwnResult(t *testing.T) {
	r, _, _, _ := historyRunner(t)
	g := &generator{replies: []string{
		codeCall(`return "a".repeat(4000)+"selected"+"b".repeat(4000)`),
		codeCall("return 2"),
		"done",
	}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "calculate", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[1]), "selected") {
		t.Fatal("missing first delivery")
	}
	var receipt struct {
		Restore string `json:"saved_result"`
	}
	for _, m := range g.requests[2].Messages {
		if m.Role == "tool" && json.Unmarshal([]byte(m.Content), &receipt) == nil && receipt.Restore != "" {
			break
		}
	}
	if receipt.Restore == "" {
		t.Fatal("missing recovery handle after consumption")
	}
	g.replies = append(g.replies, codeCall("const {value}="+receipt.Restore+";return String(value.result).slice(4000,4008)"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[4]), `"result":"selected"`) {
		t.Fatal("calculated value not restored")
	}
}

func TestFreshReadReusesOnlyTheSameVisibleRange(t *testing.T) {
	r, root, _, _ := historyRunner(t)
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
	var ref struct {
		Saved string `json:"saved_result"`
	}
	if err := json.Unmarshal([]byte(repeated), &ref); err != nil || ref.Saved == "" {
		t.Fatal(err)
	}
	g.replies = append(g.replies, codeCall("const {value}="+ref.Saved+";return String(value.result).length"), "done")
	if _, err := r.Run(t.Context(), "recover", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[6]), `"result":601`) {
		t.Fatal("rechecked original not found")
	}
}

func TestRecalledResultsStayTogetherForComparison(t *testing.T) {
	r, _, _, _ := historyRunner(t)
	g := &generator{replies: []string{
		codeCall(`return "before".repeat(800)+"x".repeat(600)`),
		codeCall(`return "after".repeat(800)+"x".repeat(600)`),
		codeCall("return 1"), "done",
	}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "record", emit); err != nil {
		t.Fatal(err)
	}
	var reads []string
	for _, m := range g.requests[3].Messages {
		var receipt struct {
			Restore string `json:"saved_result"`
		}
		if m.Role == "tool" && json.Unmarshal([]byte(m.Content), &receipt) == nil && receipt.Restore != "" {
			reads = append(reads, receipt.Restore)
		}
	}
	if len(reads) != 2 {
		t.Fatalf("expected two saved calculations, got %d", len(reads))
	}
	original := codeCall("const {value}=" + reads[0] + "; return value.result")
	g.replies = append(g.replies, original, codeCall("return ("+reads[1]+").value.result"), original,
		codeCall("return ("+reads[0]+").value.result"),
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
