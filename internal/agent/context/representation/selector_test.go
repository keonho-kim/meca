// Purpose: Verify optional-transform memory admission, execution lifetime and zero-work failure fallback.
// Pattern: Selector contract tests.
// Usage: go test ./internal/agent/context/representation.
// Related: internal/agent/context/representation/selector.go, internal/processmemory/context.go.
package representation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/processmemory/memorytest"
)

type selectorCounter struct {
	calls int
	err   error
}

func (c *selectorCounter) CompareTextTokens(context.Context, string, string, string) (int, int, error) {
	c.calls++
	return 1000, 500, c.err
}

func TestSelectorMemoryAdmissionAndRelease(t *testing.T) {
	occupied := processmemory.NewContextLease()
	defer occupied.Close()
	working := memorytest.AvailableContext()
	if err := occupied.Resize(working); err != nil {
		t.Fatal(err)
	}
	g := &selectorCounter{}
	selector := NewSelector("test-model", g)
	text, _ := json.Marshal(strings.Repeat("<Panel a={x && y}>test</Panel>\n", 100))
	source := `{"status":"completed","result":` + string(text) + `}`
	project := func(text string) string { return selector.Select(t.Context(), text).Content }
	if project(source) != source || g.calls != 0 {
		t.Fatal("optional transform bypassed aggregate context admission")
	}
	occupied.Close()
	if project(source) == source || g.calls != 1 {
		t.Fatal("released context budget was not reusable")
	}
	probe := processmemory.NewContextLease()
	defer probe.Close()
	if err := probe.Resize(working); err != nil {
		t.Fatal("temporary transform reservation leaked", err)
	}
}

func TestSelectorFailureEndsWithItsExecution(t *testing.T) {
	source := htmlFixture()
	counter := &selectorCounter{err: errors.New("offline tokenizer")}
	selector := NewSelector("test-model", counter)
	for attempt := range 3 {
		result := selector.Select(t.Context(), source)
		if result.Content != source || result.Measured != (attempt == 0) {
			t.Fatal("failed optional feature continued processing", result)
		}
	}
	counter.err = nil
	result := NewSelector("test-model", counter).Select(t.Context(), source)
	if result.Content == source || result.Err != nil || counter.calls != 2 {
		t.Fatal("optional failure escaped its execution", result, counter.calls)
	}
}
