// Purpose: Expose bearer-only HTTP registration, response and chunked host SSE delivery.
// Pattern: Independent execution transport with bounded framing.
// Usage: Every server protocol mounts these routes; UI observer connections remain separate.
// Related: internal/serverapi/host.go, internal/serverapi/transport.go.
package serverapi

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"connectrpc.com/connect/v2"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/serverapi/admission"
	"github.com/keonho-kim/meca/internal/serverapi/eventstream"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"github.com/keonho-kim/meca/internal/serverapi/gen/mecav1/mecav1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func (t *Transport) hostHTTP(w http.ResponseWriter, r *http.Request) {
	if !t.bearerAuthenticated(r) {
		writeAuthError(w, r)
		return
	}
	if r.Method == "GET" {
		t.hostSSE(w, r)
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		http.Error(w, diag.Text(diag.ServerapiContentTypeMustBeApplicationJSON), http.StatusUnsupportedMediaType)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		http.Error(w, diag.Text(diag.HostInvalid, "input"), http.StatusBadRequest)
		return
	}
	var reply proto.Message
	if r.URL.Path == "/v1/host" {
		var v v1.HostRegistration
		if err = protojson.Unmarshal(body, &v); err == nil {
			reply, err = t.api.RegisterHost(r.Context(), &v)
		}
	} else {
		var v v1.HostResponse
		if err = protojson.Unmarshal(body, &v); err == nil {
			if r.PathValue("call") != v.CallId {
				http.Error(w, diag.Text(diag.HostInvalid, "call identity"), http.StatusBadRequest)
				return
			}
			reply, err = t.api.RespondHost(r.Context(), &v)
		}
	}
	if err != nil {
		t.writeHostError(w, err)
		return
	}
	encoded, err := protojson.Marshal(reply)
	if err != nil {
		http.Error(w, diag.Text(diag.HostInvalid, "response encoding"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(encoded)
}

func (t *Transport) hostSSE(w http.ResponseWriter, r *http.Request) {
	query, queryErr := url.ParseQuery(r.URL.RawQuery)
	if queryErr != nil {
		http.Error(w, diag.Text(diag.HostInvalid, "query"), http.StatusBadRequest)
		return
	}
	for k, v := range query {
		if (k != "connection_id" && k != "after") || len(v) != 1 {
			http.Error(w, diag.Text(diag.HostInvalid, "query"), http.StatusBadRequest)
			return
		}
	}
	after := query.Get("after")
	if header := r.Header.Get("Last-Event-ID"); header != "" {
		after = header
	}
	var cursor uint64
	var err error
	if after != "" {
		cursor, err = strconv.ParseUint(after, 10, 64)
		if err != nil {
			http.Error(w, diag.Text(diag.HostInvalid, "cursor"), http.StatusBadRequest)
			return
		}
	}
	if t.api.Host == nil {
		http.Error(w, diag.Text(diag.HostUnavailable), http.StatusServiceUnavailable)
		return
	}
	release, err := t.api.Host.Subscribe(query.Get("connection_id"))
	if err != nil {
		t.writeHostError(w, t.api.rpcError(err))
		return
	}
	defer release()
	writer, err := eventstream.New(w)
	if err != nil {
		return
	}
	for {
		poll, stop := context.WithTimeout(r.Context(), time.Second)
		events, err := t.api.Host.Events(poll, query.Get("connection_id"), cursor)
		stop()
		if err != nil {
			if r.Context().Err() != nil {
				return
			}
			if err == context.DeadlineExceeded {
				if writer.Heartbeat() != nil {
					return
				}
				continue
			}
			return
		}
		for _, e := range events {
			if err := sendHostParts(e, func(v *v1.HostEvent) error {
				body, err := protojson.Marshal(v)
				if err != nil {
					return err
				}
				id := ""
				if v.Part+1 == v.Parts {
					id = strconv.FormatUint(v.Cursor, 10)
				}
				if err := writer.Send("call", id, body); err != nil {
					return err
				}
				return writer.Flush()
			}); err != nil {
				return
			}
			cursor = e.Cursor
		}
	}
}
func sendHostParts(e host.Envelope, send func(*v1.HostEvent) error) error {
	const chunk = 512 << 10
	parts := max(1, (len(e.Payload)+chunk-1)/chunk)
	var deadline string
	if !e.Deadline.IsZero() {
		deadline = e.Deadline.UTC().Format(time.RFC3339Nano)
	}
	for i := 0; i < parts; i++ {
		start, end := i*chunk, min((i+1)*chunk, len(e.Payload))
		v := &v1.HostEvent{Cursor: e.Cursor, ConnectionId: e.Connection, CallId: e.Call, Kind: e.Kind, WorkspaceId: e.Scope.Workspace, SessionId: e.Scope.Session, TaskId: e.Scope.Task, Agent: e.Scope.Agent, Deadline: deadline, Payload: e.Payload[start:end], Part: uint32(i), Parts: uint32(parts)}
		if err := send(v); err != nil {
			return err
		}
	}
	return nil
}
func (a *API) WatchHost(ctx context.Context, v *v1.HostWatch, stream mecav1connect.HostServiceWatchHostServerStream) error {
	if a.Host == nil {
		return a.rpcError(fault.New(diag.Unavailable, diag.HostUnavailable))
	}
	admission.ReleaseInput(ctx)
	release, err := a.Host.Subscribe(v.ConnectionId)
	if err != nil {
		return a.rpcError(err)
	}
	defer release()
	for {
		events, err := a.Host.Events(ctx, v.ConnectionId, v.After)
		if err != nil {
			return a.rpcError(err)
		}
		for _, e := range events {
			if err := sendHostParts(e, stream.Send); err != nil {
				return err
			}
			v.After = e.Cursor
		}
	}
}

func (t *Transport) writeHostError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch connect.CodeOf(err) {
	case connect.CodeUnavailable:
		status = http.StatusServiceUnavailable
	case connect.CodeResourceExhausted:
		status = http.StatusTooManyRequests
	case connect.CodeAborted:
		status = http.StatusConflict
	case connect.CodeNotFound:
		status = http.StatusNotFound
	case connect.CodeCanceled:
		status = http.StatusRequestTimeout
	}
	message := err.Error()
	if t.api.Redact != nil {
		message = t.api.Redact(message)
	}
	http.Error(w, message, status)
}
