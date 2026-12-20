// Purpose: Verify generated host RPC handlers share registration, streaming and response contracts.
// Pattern: Native Connect integration over a real HTTP listener.
// Usage: go test ./internal/serverapi -run TestHostRPC.
// Related: internal/serverapi/rpc.go, api/meca/v1/host.proto.
package serverapi

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/keonho-kim/meca/internal/host"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"github.com/keonho-kim/meca/internal/serverapi/gen/mecav1/mecav1connect"
)

func TestHostRPC(t *testing.T) {
	for _, kind := range []string{"connect", "grpc", "grpc-web"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, nil)
			f.api.Host = host.New()
			defer f.api.Host.Close()
			wire := tlsWire(t, kind, f.api)
			var options []connecthttp.Option
			if kind == "grpc" {
				options = append(options, connecthttp.WithGRPC())
			}
			if kind == "grpc-web" {
				options = append(options, connecthttp.WithGRPCWeb())
			}
			client := mecav1connect.NewHostServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: bearerTransport{base: wire.http.Transport}}, wire.url, options...)))
			registered, err := client.RegisterHost(t.Context(), &v1.HostRegistration{Manifest: &v1.HostManifest{Protocol: host.Protocol, App: "rpc", Version: "v1", Models: []*v1.HostModel{{Ref: "chat", Source: "synthetic", Streaming: true, Info: &v1.HostModelInfo{Id: "example-model", ContextWindow: 32768}}}}})
			if err != nil {
				t.Fatal(err)
			}
			call, err := f.api.Host.Begin(t.Context(), registered.Id, "model.prepare", []byte(`{}`))
			if err != nil {
				t.Fatal(err)
			}
			defer call.Release()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stream, err := client.WatchHost(ctx, &v1.HostWatch{ConnectionId: registered.Id})
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			event, err := stream.Receive()
			if err != nil || event.CallId != call.ID || event.Deadline != "" {
				t.Fatal(event, err)
			}
			ack, err := client.RespondHost(t.Context(), &v1.HostResponse{ConnectionId: registered.Id, CallId: call.ID, Sequence: 1, Kind: "done", Payload: []byte(`{}`)})
			if err != nil || ack.Sequence != 1 {
				t.Fatal(ack, err)
			}
			if _, err := call.Next(t.Context()); err != nil {
				t.Fatal(err)
			}
			cancel()
		})
	}
}
