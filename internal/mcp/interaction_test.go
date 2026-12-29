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

	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestElicitCorrectedInput(t *testing.T) {
	r := New(t.TempDir(), t.TempDir(), nil)
	defer r.Close()
	c := &connection{active: make(map[*inputClock]struct{})}
	_, end, err := r.begin(t.Context(), c, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	ready := make(chan struct{}, 2)
	r.SetInputHandler(func() { ready <- struct{}{} })
	done := make(chan error, 1)
	go func() {
		result, err := r.elicit(t.Context(), entry{}, c, &sdk.ElicitParams{Message: "Name", RequestedSchema: json.RawMessage(`{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`)})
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
	var cleared bool
	r.SetInputHandler(func() { cleared = true })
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
	if !cleared || len(ready) != 0 {
		t.Fatal("input completion did not reach only the current workspace view")
	}
}

func TestProgressKeepsActiveToolAlive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := New("", "", nil)
		c := &connection{active: make(map[*inputClock]struct{})}
		r.live["test"] = c
		clock, end, err := r.begin(t.Context(), c, false, true)
		if err != nil {
			t.Fatal(err)
		}
		defer end()
		silent, finish, err := r.begin(t.Context(), c, false, true)
		if err != nil {
			t.Fatal(err)
		}
		defer finish()
		ctx, quiet := clock.Context(), silent.Context()
		for i := range 12 {
			time.Sleep(time.Minute)
			r.record(c, "progress", &sdk.ProgressNotificationParams{ProgressToken: clock.token, Progress: float64(i)})
		}
		if context.Cause(quiet) != context.DeadlineExceeded {
			t.Fatal("peer progress kept the silent call alive")
		}
		if ctx.Err() != nil {
			t.Fatal("active operation stopped", ctx.Err())
		}
		time.Sleep(time.Minute)
		r.record(c, "progress", &sdk.ProgressNotificationParams{ProgressToken: "unrelated", Progress: 13})
		time.Sleep(time.Minute)
		if context.Cause(ctx) != context.DeadlineExceeded {
			t.Fatal("silent operation still running")
		}
	})
}

func TestConcurrentQuestionsStayWithTheirSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := New("", "", nil)
		c := &connection{active: make(map[*inputClock]struct{})}
		start := func(id string) (func(), <-chan error) {
			clock, end, err := r.begin(tool.WithSession(t.Context(), id), c, false, true)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				ctx := context.WithValue(clock.Context(), clockKey{}, clock)
				_, err := r.ask(ctx, entry{}, c, "elicitation", struct{}{})
				done <- err
			}()
			return end, done
		}
		cancel, a := start("a")
		finish, b := start("b")
		defer finish()
		synctest.Wait()
		cancel()
		if err := <-a; err != context.Canceled {
			t.Fatal("cancel", err)
		}
		pending, _ := r.interact(Request{Action: "pending"})
		qs := pending.([]question)
		if len(qs) != 1 || qs[0].Session != "b" {
			t.Fatal("question lost or routed to a different peer")
		}
		data, _ := json.Marshal(answer{ID: qs[0].ID, Action: "decline"})
		if _, err := r.interact(Request{Action: "respond", Params: data}); err != nil {
			t.Fatal(err)
		}
		if err := <-b; err != nil {
			t.Fatal(err)
		}
	})
}
