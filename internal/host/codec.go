// Purpose: Preserve native JSON argument/result bytes across JavaScript host boundaries.
// Pattern: Lossless JSON envelopes over binary protocol payloads.
// Usage: External model/tool adapters and reference hosts use these codecs.
// Related: internal/agent/model/model.go, internal/agent/tool/call.go.
package host

import (
	"bytes"
	"encoding/json"
	"io"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type NativeCall struct {
	ID                string
	Name              string
	ExecutionID       string
	ParentExecutionID string
	BatchID           string
	Arguments         []byte
}

func EncodeCall(c tool.Call) NativeCall {
	return NativeCall{c.ID, c.Name, c.ExecutionID, c.ParentExecutionID, c.BatchID, c.Arguments}
}
func (c NativeCall) Native() tool.Call {
	return tool.Call{ID: c.ID, Name: c.Name, ExecutionID: c.ExecutionID, ParentExecutionID: c.ParentExecutionID, BatchID: c.BatchID, Arguments: c.Arguments}
}

type Message struct {
	model.Message
	Source *NativeSource `json:"source,omitempty"`
	Calls  []NativeCall
}
type ModelRequest struct {
	model.Request
	IdleTimeout int64 `json:",string"`
	Messages    []Message
}

func EncodeRequest(r model.Request) ModelRequest {
	out := ModelRequest{Request: r, IdleTimeout: int64(r.IdleTimeout)}
	out.Request.Messages = nil
	if r.Messages != nil {
		out.Messages = make([]Message, len(r.Messages))
	}
	for i, m := range r.Messages {
		v := Message{Message: m, Source: EncodeSource(m.Source)}
		v.Message.Calls = nil
		v.Message.Source = nil
		if m.Calls != nil {
			v.Calls = make([]NativeCall, len(m.Calls))
		}
		for j, c := range m.Calls {
			v.Calls[j] = EncodeCall(c)
		}
		out.Messages[i] = v
	}
	return out
}
func (r ModelRequest) Native() model.Request {
	out := r.Request
	out.IdleTimeout = time.Duration(r.IdleTimeout)
	out.Messages = nil
	if r.Messages != nil {
		out.Messages = make([]model.Message, len(r.Messages))
	}
	for i, m := range r.Messages {
		v := m.Message
		v.Source = m.Source.native()
		v.Calls = nil
		if m.Calls != nil {
			v.Calls = make([]tool.Call, len(m.Calls))
		}
		for j, c := range m.Calls {
			v.Calls[j] = c.Native()
		}
		out.Messages[i] = v
	}
	return out
}

type ModelEvent struct {
	model.Event
	DecodeDuration int64 `json:",string"`
	InputBytes     int64 `json:",string"`
	Usage          *NativeUsage
	Calls          []NativeCall
}

func (e ModelEvent) Native() model.Event {
	v := e.Event
	v.DecodeDuration = time.Duration(e.DecodeDuration)
	v.InputBytes = e.InputBytes
	v.Usage = e.Usage.native()
	for _, c := range e.Calls {
		v.Calls = append(v.Calls, c.Native())
	}
	return v
}

type ToolResult struct {
	tool.Result
	Started *bool
	Source  *NativeSource `json:"source,omitempty"`
	Content []byte
	Capture []byte
}

func (r ToolResult) Native() tool.Result {
	v := r.Result
	if r.Started != nil {
		v.Started, v.StartedKnown = *r.Started, true
	}
	v.Source = r.Source.native()
	v.Content = r.Content
	v.Capture = r.Capture
	return v
}

func Decode(body []byte, target any) error {
	d := json.NewDecoder(bytes.NewBuffer(body))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return fault.New(diag.InvalidArgument, diag.HostInvalid, "payload encoding")
	}
	if d.Decode(new(any)) != io.EOF {
		return fault.New(diag.InvalidArgument, diag.HostInvalid, "trailing payload")
	}
	return nil
}
