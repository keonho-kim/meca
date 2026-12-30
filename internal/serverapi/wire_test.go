// Purpose: Exercise actual TLS HTTP, WebSocket and RPC clients against the selected transport.
// Pattern: Network contract test adapters.
// Usage: transports_test.go compares the same engine scenario across wire protocols.
// Related: internal/serverapi/http.go, internal/serverapi/socket.go, internal/serverapi/rpc.go.
package serverapi

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/coder/websocket"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"github.com/keonho-kim/meca/internal/serverapi/gen/mecav1/mecav1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type observer struct {
	next  func() (*v1.Notification, error)
	close func() error
}
type wireClient struct {
	rpc   *connect.Client
	call  func(context.Context, *v1.Command) (*v1.Reply, error)
	watch func(context.Context, string) (observer, error)
	url   string
	http  *http.Client
}

// Authentication is left to the caller so rejection tests use the same socket.
func (w wireClient) socket(ctx context.Context) (*websocket.Conn, error) {
	conn, _, err := websocket.Dial(ctx, strings.Replace(w.url, "https:", "wss:", 1)+"/v1/socket", &websocket.DialOptions{HTTPClient: w.http})
	if err == nil {
		conn.SetReadLimit(8 << 20)
	}
	return conn, err
}

func (f *fixture) openSocket(t *testing.T) (context.Context, *websocket.Conn) {
	t.Helper()
	w := tlsWire(t, "socket", f.api)
	ctx := deadline(t)
	conn, err := w.socket(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return ctx, conn
}

func tlsWire(t *testing.T, kind string, api *API) wireClient {
	t.Helper()
	protocol := strings.TrimSuffix(kind, "-binary")
	if strings.HasPrefix(kind, "grpc") || kind == "connect" {
		protocol = "grpc"
	}
	srv := httptest.NewUnstartedServer(nil)
	transport, err := newTransport(t.Context(), api, protocol, testToken, []string{srv.Listener.Addr().String()}, []string{"https://frontend.example"})
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	srv.Config.Handler = transport
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	t.Cleanup(transport.Close)
	w := wireClient{url: srv.URL, http: srv.Client()}
	switch kind {
	case "sse", "sse-binary":
		media, marshal, unmarshal := "application/json", protojson.Marshal, protojson.Unmarshal
		if kind == "sse-binary" {
			media, marshal, unmarshal = binaryMedia, proto.Marshal, proto.Unmarshal
		}
		w.call = func(ctx context.Context, cmd *v1.Command) (*v1.Reply, error) {
			body, err := marshal(cmd)
			if err != nil {
				return nil, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/command", bytes.NewReader(body))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Authorization", "Bearer "+testToken)
			req.Header.Set("Content-Type", media)
			req.Header.Set("Accept", media)
			res, err := w.http.Do(req)
			if err != nil {
				return nil, err
			}
			defer res.Body.Close()
			data, err := io.ReadAll(res.Body)
			if err != nil {
				return nil, err
			}
			var reply v1.Reply
			err = unmarshal(data, &reply)
			return &reply, err
		}
		w.watch = func(ctx context.Context, cursor string) (observer, error) {
			stream, err := w.stream(ctx, "/v1/events", cursor)
			if err != nil {
				return observer{}, err
			}
			return observer{close: stream.close, next: func() (*v1.Notification, error) {
				var n v1.Notification
				err := stream.read(&n)
				return &n, err
			}}, nil
		}
	case "socket", "socket-binary":
		encoding, marshal, unmarshal := websocket.MessageText, protojson.Marshal, protojson.Unmarshal
		if kind == "socket-binary" {
			encoding, marshal, unmarshal = websocket.MessageBinary, proto.Marshal, proto.Unmarshal
		}

		dial := func(ctx context.Context) (*websocket.Conn, error) {
			conn, err := w.socket(ctx)
			if err != nil {
				return nil, err
			}
			body, _ := marshal(&v1.SocketFrame{Body: &v1.SocketFrame_Authenticate{Authenticate: testToken}})
			if err := conn.Write(ctx, encoding, body); err != nil {
				_ = conn.CloseNow()
				return nil, err
			}
			if format, _, err := conn.Read(ctx); err != nil || format != encoding {
				_ = conn.CloseNow()
				return nil, fmt.Errorf("socket authentication response %d: %v", format, err)
			}
			return conn, nil
		}
		w.call = func(ctx context.Context, cmd *v1.Command) (*v1.Reply, error) {
			conn, err := dial(ctx)
			if err != nil {
				return nil, err
			}
			defer conn.CloseNow()
			cmd.Id = "control"
			body, _ := marshal(&v1.SocketFrame{Body: &v1.SocketFrame_Command{Command: cmd}})
			if err := conn.Write(ctx, encoding, body); err != nil {
				return nil, err
			}
			_, body, err = conn.Read(ctx)
			if err != nil {
				return nil, err
			}
			var n v1.Notification
			err = unmarshal(body, &n)
			return n.GetReply(), err
		}
		w.watch = func(ctx context.Context, cursor string) (observer, error) {
			conn, err := dial(ctx)
			if err != nil {
				return observer{}, err
			}
			body, _ := marshal(&v1.SocketFrame{Body: &v1.SocketFrame_Watch{Watch: &v1.WatchRequest{Cursor: cursor}}})
			if err := conn.Write(ctx, encoding, body); err != nil {
				_ = conn.CloseNow()
				return observer{}, err
			}
			return observer{close: conn.CloseNow, next: func() (*v1.Notification, error) {
				_, body, err := conn.Read(ctx)
				if err != nil {
					return nil, err
				}
				var n v1.Notification
				err = unmarshal(body, &n)
				return &n, err
			}}, nil
		}
	default:
		var options []connecthttp.Option
		if kind == "grpc" {
			options = append(options, connecthttp.WithGRPC())
		}
		if kind == "grpc-web" {
			options = append(options, connecthttp.WithGRPCWeb())
		}
		client := &http.Client{Transport: bearerTransport{base: w.http.Transport}}
		w.rpc = connect.NewClient(connecthttp.NewTransport(client, srv.URL, options...))
		rpc := mecav1connect.NewMecaServiceClient(w.rpc)
		w.call = rpc.Call
		w.watch = func(ctx context.Context, cursor string) (observer, error) {
			stream, err := rpc.WatchEvents(ctx, &v1.WatchRequest{Cursor: cursor})
			if err != nil {
				return observer{}, err
			}
			return observer{next: stream.Receive, close: stream.Close}, nil
		}
	}
	return w
}

type bearerTransport struct{ base http.RoundTripper }

func (b bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	copy.Header.Set("Authorization", "Bearer "+testToken)
	return b.base.RoundTrip(copy)
}

func call(t *testing.T, ctx context.Context, w wireClient, cmd *v1.Command) *v1.Reply {
	t.Helper()
	reply, err := w.call(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if reply == nil || reply.GetError() != nil {
		t.Fatalf("reply=%v", reply)
	}
	return reply
}
func next(t *testing.T, o observer) *v1.Notification {
	t.Helper()
	n, err := o.next()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

type eventReader struct {
	scanner *bufio.Scanner
	close   func() error
}

func (w wireClient) stream(ctx context.Context, path, cursor string) (eventReader, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.url+path, nil)
	if err != nil {
		return eventReader{}, err
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	if cursor != "" {
		req.Header.Set("Last-Event-ID", cursor)
	}
	res, err := w.http.Do(req)
	if err != nil {
		return eventReader{}, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return eventReader{}, fmt.Errorf("SSE status %d", res.StatusCode)
	}
	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	return eventReader{scanner, res.Body.Close}, nil
}

func (r eventReader) read(msg proto.Message) error {
	for r.scanner.Scan() {
		if body, ok := strings.CutPrefix(r.scanner.Text(), "data: "); ok {
			return protojson.Unmarshal([]byte(body), msg)
		}
	}
	if err := r.scanner.Err(); err != nil {
		return err
	}
	return io.EOF
}
