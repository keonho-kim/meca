// Purpose: Verify automatic and explicit output budgets respect serving capacity.
// Pattern: Table-driven contract tests.
// Usage: go test ./internal/agent/model -run TestOutputBudget.
// Related: internal/agent/model/output.go.
package model

import "testing"

func TestOutputBudget(t *testing.T) {
	for _, tc := range []struct {
		name                                     string
		requested, capacity, server, input, want int
	}{
		{"automatic", 0, 262144, 0, 0, 16384},
		{"unknown context", 0, 0, 0, 0, 16384},
		{"unknown context and explicit output", 4096, 0, 2048, 0, 2048},
		{"unknown input", 0, 1025, 0, 0, 512},
		{"server output", 0, 262144, 4096, 0, 4096},
		{"remaining input", 0, 262144, 0, 260000, 2144},
		{"manual", 12800, 262144, 0, 0, 12800},
		{"large manual", 100000, 262144, 0, 0, 100000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (Request{MaxOutput: tc.requested}).OutputBudget(tc.capacity, tc.server, tc.input)
			if err != nil || got != tc.want {
				t.Fatalf("got %d, %v; want %d", got, err, tc.want)
			}
		})
	}
	if _, err := (Request{}).OutputBudget(1024, 0, 1024); err == nil {
		t.Fatal("exhausted context accepted")
	}
}

func TestResponseDemandIsLocalAndRespectsMeasuredCapacity(t *testing.T) {
	var r Request
	limit := func(input int) int {
		t.Helper()
		n, err := r.OutputBudget(128000, 32000, input)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	start := limit(0)
	peer := r
	r.AutoOutput.Observe(24000)
	if limit(0) != 32000 || limit(127900) != 100 {
		t.Fatal("demand must fit both output and context limits")
	}
	r.AutoOutput.Observe(100)
	r.AutoOutput.Observe(100)
	cooled := limit(0)
	if cooled <= start || cooled >= 32000 {
		t.Fatal("a recent peak should cool gradually", cooled)
	}
	r.EstimatedInput = 127999
	if n := limit(0); n <= 1 || n >= start || limit(100) != cooled {
		t.Fatal("an estimate starved the reply or overrode exact input")
	}
	if n, err := peer.OutputBudget(128000, 32000, 0); err != nil || n != start {
		t.Fatal("peer inherited another participant's usage", n, err)
	}
}
