// Purpose: Resolve saved references in the same order as the script's parallel calls.
// Pattern: Force a later command to complete first, then recover the originals.
// Usage: go test ./internal/agent/run -run TestParallelReferenceOrder.
// Related: internal/agent/run/code_async_test.go, internal/agent/run/code_result.go.
package run

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/tools/local"
)

func TestParallelReferenceOrder(t *testing.T) {
	r, _, _, _ := historyRunner(t)
	r.Tools = &pipelineTools{Executor: r.Tools.(*local.Executor), release: make(chan struct{})}
	g := &generator{replies: []string{codeCall(`
  const calls=[
   tools.command({action:"run", command:"printf slow"}),
   tools.command({action:"run", command:"printf fast"})
  ]
  await calls[1]
  await tools.command({action:"run",command:"printf continuation"})
  const results=await Promise.all(calls)
  return results.map(r=>r.value.stdout)
 `), "done"}}
	r.Generator = g
	if _, err := r.Run(t.Context(), "run", emit); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Refs   []string `json:"sources"`
		Result []string
	}
	if err := json.Unmarshal([]byte(latestCodeOutput(g.requests[1])), &report); err != nil || len(report.Refs) != 3 || strings.Join(report.Result, ",") != "slow,fast" {
		t.Fatalf("missing command results: %+v %v", report, err)
	}
	g.replies = append(g.replies, codeCall("return [(await tools.history({action:\"read\",ref:\""+report.Refs[0]+"\"})).value.stdout,(await tools.history({action:\"read\",ref:\""+report.Refs[1]+"\"})).value.stdout]"), "done")
	if _, err := r.Run(t.Context(), "restore", emit); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(latestCodeOutput(g.requests[3]), `"result":["slow","fast"]`) {
		t.Fatalf("references crossed: %s", latestCodeOutput(g.requests[3]))
	}
}
