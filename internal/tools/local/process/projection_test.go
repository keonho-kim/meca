// Purpose: Verify output-memory admission across independent registries and release on projection failures.
// Pattern: Controlled concurrent budget and collector regression tests.
// Usage: go test -race ./internal/tools/local/process -run TestProjection.
// Related: internal/tools/local/process/projection.go, internal/tools/local/process/projection_read.go.
package process

import (
	"testing"
	"testing/synctest"
)

func TestProjectionBudgetIsSharedAcrossRegistries(t *testing.T) {
	ctx := WithProjectionBudget(t.Context())
	var a, b Registry
	a.Begin(ctx)
	defer a.End()
	b.Begin(ctx)
	defer b.End()
	if a.ProjectionBudget() != b.ProjectionBudget() {
		t.Fatal("team registries did not share output admission")
	}
}
func TestProjectionBudgetSerializesOnlyLargeMaterializations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var budget ProjectionBudget
		release, err := budget.Acquire(t.Context(), 32<<20)
		if err != nil {
			t.Fatal(err)
		}
		admitted, done := make(chan struct{}), make(chan struct{})
		go func() {
			release, err := budget.Acquire(t.Context(), 1<<20)
			close(admitted)
			if err != nil {
				t.Error(err)
				return
			}
			release()
			close(done)
		}()
		synctest.Wait()
		select {
		case <-admitted:
			t.Fatal("large projections exceeded the shared memory budget")
		default:
		}
		release()
		<-done
		put, ok := budget.TryAcquire(32 << 20)
		if !ok {
			t.Fatal("projection permit leaked")
		}
		put()
	})
}
