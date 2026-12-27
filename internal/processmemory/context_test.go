// Purpose: Bound aggregate context reservations and release them exactly once.
// Pattern: Process memory ownership contract test.
// Usage: go test -race ./internal/processmemory -run TestContextReservations.
// Related: internal/processmemory/context.go, internal/agent/run/context_memory.go.
package processmemory

import (
	"testing"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestContextReservations(t *testing.T) {
	a, b, c := NewContextLease(), NewContextLease(), NewContextLease()
	defer a.Close()
	defer b.Close()
	defer c.Close()
	_, limit := Reservations()
	working := limit - limit/8
	if err := a.Resize(working / 2); err != nil {
		t.Fatal(err)
	}
	if err := b.Resize(working / 2); err != nil {
		t.Fatal(err)
	}
	if err := c.Resize(1); fault.Code(err) != catalog.ResourceExhausted {
		t.Fatal(err)
	}
	a.Close()
	a.Close()
	if err := c.Resize(working / 2); err != nil {
		t.Fatal("released context was retained", err)
	}
}
