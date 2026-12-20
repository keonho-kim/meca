// Purpose: Keep invalid form responses editable until submission succeeds.
// Pattern: Runtime request and response round trip.
// Usage: go test ./internal/mcp.
// Related: internal/mcp/interaction.go.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestElicitCorrectedInput(t *testing.T) {
	r := New(t.TempDir(), t.TempDir(), nil)
	defer r.Close()
	ready := make(chan struct{}, 2)
	r.NotifyInput = func() { ready <- struct{}{} }
	done := make(chan error, 1)
	go func() {
		result, err := r.elicit(t.Context(), entry{}, &sdk.ElicitParams{Message: "Name", RequestedSchema: json.RawMessage(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`)})
		if err == nil && result.Content["name"] != "user" {
			err = fmt.Errorf("wrong response")
		}
		done <- err
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	}
	pending, _ := r.interact(Request{Action: "pending"})
	id := pending.([]question)[0].ID
	submit := func(form string) error {
		_, err := r.interact(Request{Action: "respond", Params: json.RawMessage(fmt.Sprintf(`{"id":%q,"action":"accept","content":%s}`, id, form))})
		return err
	}
	if submit("{}") == nil {
		t.Fatal("accepted missing value")
	}
	if err := submit(`{"name":"user"}`); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestProgressKeepsActiveToolAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := New("", "", nil)
		ctx, stop := context.WithCancelCause(t.Context())
		defer stop(context.Canceled)
		c := &connection{}
		r.live["test"] = c
		r.mu.Lock()
		clock := r.startClock(ctx, stop, c, true)
		r.mu.Unlock()
		for i := range 12 {
			time.Sleep(time.Minute)
			r.record("test", "progress", &sdk.ProgressNotificationParams{ProgressToken: clock.token, Progress: float64(i)})
		}
		if ctx.Err() != nil {
			t.Fatal("active operation stopped", ctx.Err())
		}
		time.Sleep(time.Minute)
		r.record("test", "progress", &sdk.ProgressNotificationParams{ProgressToken: "unrelated", Progress: 13})
		time.Sleep(time.Minute)
		if context.Cause(ctx) != context.DeadlineExceeded {
			t.Fatal("silent operation still running")
		}
	})
}
