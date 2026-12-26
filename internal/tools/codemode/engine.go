// Purpose: Run TS7 output in a request-owned workerd process with a checked effect boundary.
// Pattern: Serialized turn exchange with concurrent Go operations.
// Usage: Dispatch settles each committed call and receives newly ready work.
// Related: internal/tools/codemode/runtime.go, internal/tools/codemode/worker.js.
package codemode

import (
	"context"
	"encoding/json"
	"github.com/keonho-kim/meca/internal/diagnostics"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/codemode/workerd"
)

type operation struct {
	ID, Index    int
	Kind, Body   string
	Args         []any
	Continuation bool
}
type turn struct {
	Calls                                         []operation
	Output                                        [][]any
	Done, Failed, Rejected, Unresolved, Unawaited bool
	Kind, Error, Stack                            string
	Value                                         *string
}
type response struct {
	ID    int    `json:"id"`
	Value any    `json:"value"`
	Error string `json:"error,omitempty"`
	Tool  bool   `json:"tool,omitempty"`
}

type session struct {
	observe   func(string, json.RawMessage) error
	worker    *workerd.Process
	defs      []tool.Definition
	active    map[int]bool
	handlers  map[string]func([]any) (any, error)
	result    *Result
	output    output
	remaining time.Duration
	done      bool
	last      int
}

func (p Program) Run(ctx context.Context, defs []tool.Definition, dispatch Dispatch) (result Result, err error) {
	if err := ctx.Err(); err != nil {
		return result, err
	}
	compiled, problem, err := compile(ctx, p.Code, defs, p.Role)
	if err != nil {
		return Result{Problem: problem}, err
	}
	started := time.Now()
	release, err := processmemory.AcquireCode(ctx, processmemory.IsolateBytes)
	diagnostics.Phase(ctx, "code_wait", started)
	if err != nil {
		return result, err
	}
	defer release()
	w, err := workerd.Start(ctx, workerModule, compiled.Js, processmemory.IsolateBytes)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, fault.New(diag.ExecutionFailed, diag.CodeWorkerStart, err)
	}
	defer func() {
		if w != nil {
			w.Close()
		}
	}()
	w.SetReadLimit(4 * MaxArgumentBytes)
	s := session{worker: w, observe: p.Observe, defs: defs, result: &result, remaining: MaxEvaluationTime, active: make(map[int]bool),
		handlers: map[string]func([]any) (any, error){"catalog": lookup(defs, p.Role), "history": p.History.binding(ctx, &result.History)}}
	if p.Channel != nil {
		s.handlers["swarm"] = p.Channel.binding(ctx, p.Role)
	}
	s.output.redact = p.Redact
	defer func() { result.Console = s.output.encode(MaxResultBytes - len(result.Value)) }()
	calls, err := s.advance(ctx, p.options(defs))
	if err != nil || s.done {
		return result, err
	}
	if dispatch == nil || len(calls) == 0 {
		return result, fault.New(diag.FailedPrecondition, diag.CodeInvalidBridge)
	}
	// TS7 certifies a sequence of discarded direct awaits. Count full host
	// waves, never individual Promise.all replies. An inline handler may absorb
	// a wave, in which case the VM safely runs through completion.
	batch := uint32(1)
	retire := func() {
		if compiled.TerminalBatch != batch {
			return
		}
		w.Close()
		w = nil
		s.worker = nil
		release()
		result.Value = json.RawMessage("null")
	}
	retire()
	err = dispatch(ctx, calls, func(id int, reply Reply) ([]Call, error) {
		if !s.active[id] || s.done {
			return nil, fault.New(diag.Internal, diag.CodeDispatchMismatch)
		}
		delete(s.active, id)
		if len(reply.Value) > MaxToolResultBytes {
			return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool result size")
		}
		if w == nil {
			if reply.Error != "" {
				result.ToolRejected = true
				return nil, runtimeError(reply.Error)
			}
			s.done = len(s.active) == 0
			return nil, nil
		}
		// The journal and bounded observation already own a discarded result.
		if compiled.TerminalBatch > 0 && reply.Error == "" {
			reply.Value = nil
		}
		next, err := s.advance(ctx, []response{{ID: id, Value: reply.Value, Error: reply.Error, Tool: true}})
		if err == nil && len(next) > 0 {
			batch++
			retire()
		}
		return next, err
	})
	if err == nil && (!s.done || len(s.active) > 0) {
		err = fault.New(diag.Internal, diag.CodeDispatchMismatch)
	}
	return result, err
}

func (s *session) exchange(ctx context.Context, input any) (turn, error) {
	var t turn
	// Charge only execution and transport. Host operations may run indefinitely.
	deadline, cancel := context.WithTimeout(ctx, s.remaining)
	defer cancel()
	start := time.Now()
	var b []byte
	writer, err := s.worker.Writer(deadline, websocket.MessageText)
	if err == nil {
		encoder := json.NewEncoder(writer)
		encoder.SetEscapeHTML(false)
		err = encoder.Encode(input)
		if closeErr := writer.Close(); err == nil {
			err = closeErr
		}
	}
	if err == nil {
		_, b, err = s.worker.Read(deadline)
	}
	s.remaining -= time.Since(start)
	if ctx.Err() != nil {
		return t, ctx.Err()
	}
	if deadline.Err() != nil {
		return t, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "JavaScript execution time")
	}
	if err != nil {
		return t, runtimeError(err.Error())
	}
	if err = json.Unmarshal(b, &t); err != nil {
		return t, fault.Errorf(diag.CodeInvalidBridge)
	}
	return t, nil
}

func (s *session) advance(ctx context.Context, input any) ([]Call, error) {
	var calls []Call
	for {
		frame, err := s.exchange(ctx, input)
		if err != nil {
			return nil, err
		}
		for _, args := range frame.Output {
			if _, err = s.output.write(args); err != nil {
				return nil, err
			}
		}
		if frame.Done {
			return nil, s.finish(frame)
		}
		if len(frame.Calls)+len(s.active) > MaxPending {
			return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "pending calls")
		}
		var answers []response
		for _, op := range frame.Calls {
			if op.ID != s.last+1 {
				return nil, fault.Errorf(diag.CodeInvalidBridge)
			}
			s.last = op.ID
			if op.Kind == "call" {
				if op.Index < 0 || op.Index >= len(s.defs) || len(op.Body) == 0 || op.Body[0] != '{' || len(op.Body) > MaxArgumentBytes || !json.Valid([]byte(op.Body)) {
					return nil, fault.Errorf(diag.CodeInvalidBridge)
				}
				if s.result.Calls >= MaxCalls {
					return nil, fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "tool calls")
				}
				s.active[op.ID] = true
				s.result.Calls++
				calls = append(calls, Call{ID: op.ID, Name: s.defs[op.Index].Name, Arguments: json.RawMessage(op.Body), Continuation: op.Continuation})
				continue
			}
			handle := s.handlers[op.Kind]
			if handle == nil {
				return nil, fault.Errorf(diag.CodeInvalidBridge)
			}
			value, err := handle(op.Args)
			answer := response{ID: op.ID, Value: value}
			if err != nil {
				answer.Error = err.Error()
			} else if s.observe != nil && !op.Continuation {
				raw, ok := value.(json.RawMessage)
				if !ok {
					raw, err = json.Marshal(value)
					if err != nil {
						return nil, err
					}
					answer.Value = raw
				}
				if err = s.observe(op.Kind, raw); err != nil {
					return nil, err
				}
			}
			answers = append(answers, answer)
		}
		if len(answers) == 0 {
			return calls, nil
		}
		input = answers
	}
}

func (s *session) finish(t turn) error {
	s.done = true
	switch {
	case t.Failed:
		s.result.ToolRejected = t.Rejected
		if !t.Rejected {
			p := &Problem{Phase: "javascript", Kind: "Error"}
			switch t.Kind {
			case "TypeError", "ReferenceError", "RangeError", "SyntaxError":
				p.Kind = t.Kind
			}
			p.frame(t.Stack)
			s.result.Problem = p
		}
		return runtimeError(t.Error)
	case t.Unawaited || len(s.active) > 0:
		return fault.New(diag.FailedPrecondition, diag.CodeUnawaited)
	case t.Unresolved:
		return fault.New(diag.FailedPrecondition, diag.CodeUnresolved)
	case t.Value == nil:
		s.result.Value = json.RawMessage("null")
	case len(*t.Value) > MaxResultBytes:
		return fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "returned JSON size")
	default:
		value := json.RawMessage(*t.Value)
		if !json.Valid(value) {
			return fault.New(diag.InvalidArgument, diag.CodeInvalidResult, "unsupported value")
		}
		s.result.Defined = true
		s.result.Value = value
	}
	return nil
}

func runtimeError(detail string) error {
	if len(detail) > MaxErrorBytes {
		end := MaxErrorBytes
		for end > 0 && !utf8.RuneStart(detail[end]) {
			end--
		}
		detail = detail[:end] + " [message shortened]"
	}
	return fault.New(diag.ExecutionFailed, diag.CodeRuntime, detail)
}
