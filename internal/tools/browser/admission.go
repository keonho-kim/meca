// Purpose: Bound simultaneous external browser sessions independently of task concurrency.
// Pattern: Cancellable admission with a nonblocking path for existing slot owners.
// Usage: Session.start acquires before provisioning and Close releases after confirmed shutdown.
// Related: internal/tools/browser/session.go, internal/diagnostics/catalog/browser.go.
package browser

import (
	"context"
	"os"
	"strconv"
	"sync"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
)

var browserCapacity = sync.OnceValues(func() (*surface.Pool, error) {
	maximum := 3
	if value := os.Getenv("MECA_BROWSER_MAX_SESSIONS"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			return nil, fault.New(diag.InvalidArgument, diag.BrowserCapacityInvalid)
		}
		maximum = parsed
	}
	return surface.NewPool("browser", maximum), nil
})

func checkPressure() error {
	pressure, err := processmemory.Pressure()
	if err != nil {
		return fault.Errorf(diag.BrowserMemoryObservation, err)
	}
	if pressure {
		return fault.New(diag.ResourceExhausted, diag.BrowserMemoryPressure)
	}
	return nil
}

func (e *Engine) acquire(ctx context.Context, holdsSlot bool) (func(), error) {

	slots, err := browserCapacity()
	if err != nil {
		return nil, err
	}
	var stop <-chan struct{}
	if e != nil {
		stop = e.stop
	}
	release, err := slots.Acquire(ctx, stop, !holdsSlot)
	if err != nil {
		return nil, err
	}
	if err = checkPressure(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
