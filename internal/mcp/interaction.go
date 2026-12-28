// Purpose: Deliver server input requests to the workspace owner without involving model context.
// Pattern: Bounded request and response rendezvous.
// Usage: OAuth and elicitation handlers wait for an authenticated response or cancellation.
// Related: internal/mcp/client.go, internal/mcp/runtime.go.
package mcp

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/agent/tool"
)

const inputIdle = 90 * time.Second

type inputClock struct {
	interactive bool
	stop        context.CancelCauseFunc
	token       string
	until       time.Time
	progress    float64
	seen        bool
	ctx         context.Context
	timer       *time.Timer
	waiting     int
}

// Caller holds Runtime.mu. The callback rechecks the deadline if a reset
// races an already scheduled expiry or a user interaction.
func (c *inputClock) arm() {
	c.until = time.Now().Add(inputIdle)
	if c.timer != nil {
		c.timer.Reset(inputIdle)
	}
}

type question struct {
	Session string `json:"session,omitempty"`
	order   uint64

	ID      string          `json:"id"`
	Server  string          `json:"server"`
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
	answer  chan answer
}

type answer struct {
	ID      string          `json:"id"`
	Action  string          `json:"action"`
	Content json.RawMessage `json:"content"`
}

func (r *Runtime) ask(ctx context.Context, e entry, c *connection, kind string, value any) (answer, error) {
	r.mu.Lock()
	if clock := c.caller(ctx); clock != nil {
		clock.interactive = true
	}
	r.mu.Unlock()
	if r.NonInteractive {
		return answer{Action: "decline"}, nil
	}
	data, err := json.Marshal(value)
	if err != nil || len(data) > 32<<10 {
		return answer{}, budget()
	}
	q := question{ID: rand.Text(), Server: e.Name, Kind: kind, Payload: data, answer: make(chan answer, 1)}
	r.mu.Lock()
	if r.closed || len(r.pending) >= 8 {
		r.mu.Unlock()
		return answer{}, budget()
	}
	if r.pending == nil {
		r.pending = make(map[string]question)
	}
	r.questionSeq++
	q.order = r.questionSeq
	clock := c.caller(ctx)
	if clock == nil {
		r.mu.Unlock()
		return answer{}, stale()
	}
	done := clock.ctx.Done()

	clock.waiting++
	clock.timer.Stop()
	q.Session = tool.SessionID(clock.ctx)

	r.pending[q.ID] = q
	r.mu.Unlock()
	if r.NotifyInput != nil {
		r.NotifyInput()
	}
	defer func() {
		r.mu.Lock()
		delete(r.pending, q.ID)
		if _, ok := c.active[clock]; ok {
			clock.waiting--
			if clock.waiting == 0 && clock.ctx.Err() == nil {
				clock.arm()
			}
		}
		r.mu.Unlock()
		if r.NotifyInput != nil {
			r.NotifyInput()
		}
	}()
	select {
	case <-ctx.Done():
		return answer{}, ctx.Err()
	case <-done:
		return answer{}, context.Cause(clock.ctx)
	case reply := <-q.answer:
		return reply, nil
	}
}

func (r *Runtime) interact(req Request) (any, error) {
	if req.Action == "pending" {
		r.mu.Lock()
		out := make([]question, 0, len(r.pending))
		for _, q := range r.pending {
			out = append(out, q)
		}
		r.mu.Unlock()
		slices.SortFunc(out, func(a, b question) int { return cmp.Compare(a.order, b.order) })
		return out, nil
	}
	var a answer
	if len(req.Params) > 64<<10 || json.Unmarshal(req.Params, &a) != nil || a.Action != "accept" && a.Action != "decline" && a.Action != "cancel" {
		return nil, invalid("input response")
	}
	r.mu.Lock()
	q, ok := r.pending[a.ID]
	r.mu.Unlock()
	if !ok {
		return nil, stale()
	}
	if a.Action == "accept" {
		if err := validateAnswer(q, a); err != nil {
			return nil, err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if current, ok := r.pending[a.ID]; !ok || current.answer != q.answer {
		return nil, stale()
	}
	delete(r.pending, a.ID)
	q.answer <- a
	return true, nil
}

func (r *Runtime) elicit(ctx context.Context, e entry, c *connection, p *sdk.ElicitParams) (*sdk.ElicitResult, error) {
	if p.URL != "" {
		u, err := url.Parse(p.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return nil, invalid("elicitation URL")
		}
	}
	a, err := r.ask(ctx, e, c, "elicitation", p)
	if err != nil {
		return nil, err
	}
	result := &sdk.ElicitResult{Action: a.Action}
	if a.Action == "accept" && p.URL == "" && json.Unmarshal(a.Content, &result.Content) != nil {
		return nil, invalid("form response")
	}
	return result, nil
}

func (r *Runtime) codeFetcher(e entry, c *connection, redirect string) auth.AuthorizationCodeFetcher {
	return func(ctx context.Context, p *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
		if !strings.HasPrefix(p.URL, "https://") {
			return nil, invalid("OAuth endpoint")
		}
		a, err := r.ask(ctx, e, c, "oauth", map[string]string{"url": p.URL, "redirect": redirect})
		if err != nil {
			return nil, err
		}
		var target string
		if a.Action != "accept" || json.Unmarshal(a.Content, &target) != nil {
			return nil, invalid("OAuth response")
		}
		u, err := url.Parse(target)
		if err != nil || u.Fragment != "" || strings.SplitN(target, "?", 2)[0] != redirect || u.Query().Get("code") == "" {
			return nil, invalid("OAuth redirect")
		}
		q := u.Query()
		return &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
	}
}

func validateAnswer(q question, a answer) error {
	var payload struct {
		URL, Redirect   string
		RequestedSchema *jsonschema.Schema
	}
	if json.Unmarshal(q.Payload, &payload) != nil {
		return invalid("input schema")
	}
	if q.Kind == "oauth" {
		var target string
		if json.Unmarshal(a.Content, &target) != nil {
			return invalid("OAuth response")
		}
		u, err := url.Parse(target)
		if err != nil || u.Fragment != "" || strings.SplitN(target, "?", 2)[0] != payload.Redirect || u.Query().Get("code") == "" {
			return invalid("OAuth redirect")
		}
		return nil
	}
	if payload.URL != "" {
		return nil
	}
	var fields map[string]any
	if json.Unmarshal(a.Content, &fields) != nil || fields == nil || payload.RequestedSchema == nil {
		return invalid("form response")
	}
	// A nil loader forbids fetching references outside the submitted schema.
	resolved, err := payload.RequestedSchema.Resolve(nil)
	if err != nil || resolved.Validate(fields) != nil {
		return invalid("form response")
	}
	return nil
}
