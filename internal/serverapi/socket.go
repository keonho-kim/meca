// Purpose: Authenticate browser WebSockets and multiplex controls with an independent event subscription.
// Pattern: Bidirectional WebSocket transport adapter.
// Usage: --protocol socket exposes /v1/socket; clients authenticate in the first frame.
// Related: api/meca/v1/control.proto, internal/serverapi/security.go.
package serverapi

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/serverapi/admission"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func (t *Transport) socket(w http.ResponseWriter, r *http.Request) {
	t.serveSocket(w, r, diagcatalog.ServerapiTooManySockets, t.controlSocket)
}

// The HTTP boundary checks the origin before upgrade. Both protocols borrow
// the same stream budget until cancellation and all subscription joins finish.
func (t *Transport) serveSocket(w http.ResponseWriter, r *http.Request, busy diagcatalog.Message, run func(context.Context, context.CancelFunc, *websocket.Conn)) {
	if !admitHTTP(w, t.streams, busy) {
		return
	}
	defer func() { <-t.streams }()
	// Only an explicitly allowed external API origin needs an exception to
	// the WebSocket library's same-host check. UI sockets require sameOrigin.
	origin := r.Header.Get("Origin")
	external := origin != "" && t.origins[origin] && !sameOrigin(r)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: external, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseNow() })
	defer func() { stop(); cancel(); _ = conn.CloseNow() }()
	run(ctx, cancel, conn)
}

func (t *Transport) controlSocket(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn) {
	conn.SetReadLimit(4096)
	auth, authCancel := context.WithTimeout(ctx, 5*time.Second)
	encoding, body, err := conn.Read(auth)
	authCancel()
	// Authentication fixes the encoding for both directions, including replay.
	marshal, unmarshal := protojson.Marshal, protojson.Unmarshal
	if encoding == websocket.MessageBinary {
		marshal, unmarshal = proto.Marshal, proto.UnmarshalOptions{DiscardUnknown: true}.Unmarshal
	}
	var frame v1.SocketFrame
	if err != nil || unmarshal(body, &frame) != nil || !t.authenticates(frame.GetAuthenticate()) {
		_ = conn.Close(websocket.StatusPolicyViolation, diagcatalog.Text(diagcatalog.ServerapiAuthenticationRequired))
		return
	}
	frame.Reset()
	conn.SetReadLimit(maxRequestBytes)
	send := func(n *v1.Notification) error {
		body, err := marshal(n)
		if err != nil {
			return err
		}
		write, done := context.WithTimeout(ctx, 15*time.Second)
		defer done()
		if err := conn.Write(write, encoding, body); err != nil {
			return faults.New(diagcatalog.DeliveryFailed, diagcatalog.WrappedCause, err)
		}
		return nil
	}
	if err := send(&v1.Notification{Body: &v1.Notification_Reply{Reply: &v1.Reply{Id: "authenticate", Result: &v1.Reply_Ok{Ok: &v1.EmptyResult{}}}}}); err != nil {
		return
	}
	var watchCancel context.CancelFunc
	var watchDone chan struct{}
	stopWatch := func() {
		if watchCancel != nil {
			watchCancel()
			<-watchDone
			watchCancel = nil
		}
	}
	defer func() {
		cancel()
		stopWatch()
	}()
	for {
		frame.Reset()
		readCtx, readCancel := context.WithCancel(ctx)
		kind, reader, err := conn.Reader(readCtx)
		if err != nil {
			readCancel()
			return
		}
		input, err := admission.NewInput(t.inputs, 0)
		if err != nil {
			readCancel()
			_ = conn.Close(websocket.StatusTryAgainLater, diagcatalog.Text(diagcatalog.ServerapiServerInputMemoryBudgetIsOccupied))
			return
		}
		keep := func() bool {
			defer input.Release()
			defer frame.Reset()
			defer readCancel()
			timer := time.AfterFunc(30*time.Second, readCancel)
			defer timer.Stop()
			body, err := io.ReadAll(input.Reader(reader))
			timer.Stop()
			if err != nil {
				return false
			}
			if kind != encoding || unmarshal(body, &frame) != nil {
				_ = conn.Close(websocket.StatusInvalidFramePayloadData, diagcatalog.Text(diagcatalog.ServerapiExpectedProtobufFrame))
				return false
			}
			body = nil
			commandCtx := admission.WithInput(ctx, input)
			if err := input.Resize(int64(proto.Size(&frame)) + 4096); err != nil {
				return false
			}
			switch op := frame.GetBody().(type) {
			case *v1.SocketFrame_Command:
				if !validCorrelation(op.Command.GetId()) {
					_ = conn.Close(websocket.StatusPolicyViolation, diagcatalog.Text(diagcatalog.ServerapiCommandIDIsRequired))
					return false
				}
				reply, _ := t.api.Call(commandCtx, op.Command)
				if err := send(&v1.Notification{Body: &v1.Notification_Reply{Reply: reply}}); err != nil {
					return false
				}
			case *v1.SocketFrame_Watch:
				if proto.Size(op.Watch) > 4096 {
					_ = conn.Close(websocket.StatusPolicyViolation, diagcatalog.Text(diagcatalog.ServerapiWatchRequestExceedsBytes))
					return false
				}
				input.Release()
				stopWatch()
				watchCtx, done := context.WithCancel(ctx)
				watchCancel = done
				watchDone = make(chan struct{})
				cursor := op.Watch.GetCursor()
				taskID := op.Watch.GetTaskId()
				go func() {
					defer close(watchDone)
					watchErr := t.api.watch(watchCtx, cursor, taskID, send)
					if watchCtx.Err() == nil {
						if code := faults.Code(watchErr); code != diagcatalog.DeliveryFailed && code != diagcatalog.Canceled {
							_ = send(&v1.Notification{Body: &v1.Notification_Reply{Reply: t.api.errorReply("watch", watchErr)}})
						}
					}
				}()
			case *v1.SocketFrame_Unwatch:
				stopWatch()
			default:
				_ = conn.Close(websocket.StatusPolicyViolation, diagcatalog.Text(diagcatalog.ServerapiAuthenticateOnceThenSendCommandOr))
				return false
			}
			return true
		}()
		if !keep {
			return
		}

	}
}
