// Purpose: Adapt app-owned model preparation and normalized streams to the existing agent contracts.
// Pattern: Execution-scoped model I/O adapter.
// Usage: Server composition binds this Generator to a registered external model.
// Related: internal/host, internal/agent/model/model.go, internal/agent/run/decision_request.go.
package external

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

type Generator struct {
	Host          *host.Registry
	Connection    string
	Descriptor    host.Model
	SourceID      string
	mu            sync.Mutex
	prepared      string
	closed        bool
	imageRejected *atomic.Bool
}
type PrepareRequest struct {
	ModelRef string
	Request  host.ModelRequest
}
type Prepared struct {
	Ref         string
	Budget      model.InputBudget
	InputSource string
}
type GenerateRequest struct{ Ref string }
type TokenRequest struct{ ModelRef, Model, Before, After string }
type TokenReply struct{ Before, After int }

func New(registry *host.Registry, selected connection.Selection) (*Generator, error) {
	if selected.External == nil {
		return nil, fault.New(diag.InvalidArgument, diag.HostInvalid, "external model")
	}
	c, m, err := registry.Model(*selected.External)
	if err != nil {
		return nil, err
	}
	if selected.Model != m.Info.ID {
		return nil, fault.New(diag.Conflict, diag.HostConflict)
	}
	return &Generator{Host: registry, Connection: c.ID, Descriptor: m, SourceID: selected.Connection.ID, imageRejected: &atomic.Bool{}}, nil
}
func (g *Generator) NewRunGenerator() (model.Generator, func()) {
	v := &Generator{Host: g.Host, Connection: g.Connection, Descriptor: g.Descriptor, SourceID: g.SourceID, imageRejected: g.imageRejected}
	return v, v.Close
}
func (g *Generator) NewRunGeneratorWithBudget(int) (model.Generator, func()) {
	return g.NewRunGenerator()
}
func (g *Generator) ImageInputSupported() bool {
	return g.Descriptor.Info.ImageInput.Supported() && (g.imageRejected == nil || !g.imageRejected.Load())
}
func (g *Generator) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	g.release()
}
func (g *Generator) release() {
	if g.prepared != "" {
		g.Host.Notify(g.Connection, "release", g.prepared)
		g.prepared = ""
	}
}
func (g *Generator) Prepare(ctx context.Context, request model.Request) (model.PreparedGeneration, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return model.PreparedGeneration{}, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	g.release()
	if request.ModelID != g.Descriptor.Info.ID || len(request.Tools) > 0 && !g.Descriptor.Tools {
		return model.PreparedGeneration{}, fault.New(diag.InvalidArgument, diag.HostInvalid, "model capabilities")
	}
	for _, m := range request.Messages {
		if len(m.Images) > 0 && !g.ImageInputSupported() {
			return model.PreparedGeneration{}, &model.ImageInputError{}
		}
	}
	request.Messages = slices.Clone(request.Messages)
	for i, m := range request.Messages {
		if m.ProviderID != g.SourceID || m.ModelID != g.Descriptor.Info.ID {
			request.Messages[i].ReasoningState = nil
		}
	}
	var prepared Prepared
	retained := false
	defer func() {
		if !retained && connection.ValidExternalID(prepared.Ref) {
			g.Host.Notify(g.Connection, "release", prepared.Ref)
		}
	}()
	if err := g.Host.Invoke(ctx, g.Connection, "model.prepare", PrepareRequest{g.Descriptor.Ref, host.EncodeRequest(request)}, &prepared); err != nil {
		return model.PreparedGeneration{}, g.observeError(err)
	}
	if !connection.ValidExternalID(prepared.Ref) || prepared.Budget.InputTokens < 0 || prepared.Budget.OutputTokens < 0 || prepared.Budget.Window < 0 {
		return model.PreparedGeneration{}, fault.New(diag.InvalidArgument, diag.HostInvalid, "model preparation")
	}
	if prepared.InputSource != "tokenizer" {
		prepared.Budget.InputTokens = 0
	}
	g.prepared = prepared.Ref
	retained = true
	used := false
	return model.PreparedGeneration{BorrowedMessages: true, Budget: prepared.Budget, Send: func(ctx context.Context, emit func(model.Event) error) error {
		g.mu.Lock()
		if used || g.closed || g.prepared != prepared.Ref {
			g.mu.Unlock()
			return fault.New(diag.Conflict, diag.HostConflict)
		}
		used = true
		g.prepared = ""
		g.mu.Unlock()
		defer g.Host.Notify(g.Connection, "release", prepared.Ref)
		body, _ := json.Marshal(GenerateRequest{prepared.Ref})
		call, err := g.Host.Begin(ctx, g.Connection, "model.generate", body)
		if err != nil {
			return err
		}
		defer call.Release()
		for {
			e, err := call.Next(ctx)
			if err != nil {
				if fault.Code(err) == diag.Unavailable {
					g.mu.Lock()
					g.closed = true
					g.mu.Unlock()
				}
				return err
			}
			if e.Kind == "failed" {
				return g.observeError(host.RemoteError(e.Payload))
			}
			var value host.ModelEvent
			if err := host.Decode(e.Payload, &value); err != nil {
				return err
			}
			native := value.Native()
			if native.Done != (e.Kind == "done") || !native.Done && (len(native.Calls) > 0 || len(native.ReasoningState) > 0) {
				return fault.New(diag.InvalidArgument, diag.HostInvalid, "model completion order")
			}
			if native.Usage != nil {
				if err := native.Usage.Check(); err != nil {
					return err
				}
			}
			if err := emit(native); err != nil {
				return err
			}
			if native.Done {
				return nil
			}
		}
	}}, nil
}
func (g *Generator) Generate(ctx context.Context, request model.Request, emit func(model.Event) error) error {
	p, err := g.Prepare(ctx, request)
	if err != nil {
		return err
	}
	return p.Send(ctx, emit)
}

// TokenComparisonEnabled reports explicit host support for model.tokens.
func (g *Generator) TokenComparisonEnabled() bool { return g.Descriptor.TokenComparison }

func (g *Generator) CompareTextTokens(ctx context.Context, modelID, before, after string) (int, int, error) {
	if !g.Descriptor.TokenComparison || len(before) > 1<<20 || len(after) > 1<<20 {
		return 0, 0, fault.New(diag.Unavailable, diag.HostUnavailable)
	}
	var out TokenReply
	err := g.Host.Invoke(ctx, g.Connection, "model.tokens", TokenRequest{g.Descriptor.Ref, modelID, before, after}, &out)
	if err != nil {
		return 0, 0, err
	}
	if out.Before < 0 || out.After < 0 || out.Before > 4<<20 || out.After > 4<<20 {
		return 0, 0, fault.New(diag.InvalidArgument, diag.HostInvalid, "token count")
	}
	return out.Before, out.After, nil
}

func (g *Generator) Current() bool { return g.Host.Current(g.Connection) }

func (g *Generator) observeError(err error) error {
	var image *model.ImageInputError
	if g.imageRejected != nil && errors.As(err, &image) {
		g.imageRejected.Store(true)
	}
	return err
}
