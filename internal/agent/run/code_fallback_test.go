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
	g := &generator{replies: []string{codeCall(`for (const path of ["a","b","c"]) await tools.io({action:"read",path});`), "done"}}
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
