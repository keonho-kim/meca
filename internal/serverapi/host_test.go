// Purpose: Verify private host authentication, fencing, protocol errors and reserved response capacity.
// Pattern: Transport boundary regressions against a real application fixture.
// Usage: go test -race ./internal/serverapi -run TestHost.
// Related: internal/serverapi/host_http.go, internal/serverapi/transport.go.
package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/keonho-kim/meca/internal/host"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestHostSecurityAndReservedResponses(t *testing.T) {
	f := newFixture(t, nil)
	r := host.New()
	defer r.Close()
	f.api.Host = r
	transport, err := newTransport(t.Context(), f.api, "sse", testToken, []string{"localhost"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	body, _ := json.Marshal(host.Registration{Protocol: host.Protocol, App: "test", Version: "v1"})
	encoded, _ := protojson.Marshal(&v1.HostRegistration{RegistrationJson: body})
	request := func(path, token, origin string, data []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://localhost"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		response := httptest.NewRecorder()
		transport.ServeHTTP(response, req)
		return response
	}
	if got := request("/v1/host", "", "", encoded).Code; got != 401 {
		t.Fatal(got)
	}
	if got := request("/v1/host", testToken, "https://untrusted.test", encoded).Code; got != 403 {
		t.Fatal(got)
	}
	response := request("/v1/host", testToken, "", encoded)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var connection v1.HostConnection
	if err := protojson.Unmarshal(response.Body.Bytes(), &connection); err != nil {
		t.Fatal(err)
	}
	if request("/v1/host", testToken, "", encoded).Code != 409 {
		t.Fatal("implicit replacement accepted")
	}
	call, err := r.Begin(t.Context(), connection.Id, "model.prepare", []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	defer call.Release()
	// Only the registered host should see its private call. Watch a real
	// HTTP stream before completing the existing reserved-response scenario.
	wire := tlsWire(t, "sse", f.api)
	ctx, cancel := context.WithCancel(deadline(t))
	defer cancel()
	path := "/v1/host/events?connection_id=" + connection.Id
	if unexpected, err := wire.stream(ctx, path, "invalid"); err == nil {
		_ = unexpected.close()
		t.Fatal("malformed cursor admitted")
	}
	stream, err := wire.stream(ctx, path, "0")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.close()
	var pending v1.HostEvent
	if err := stream.read(&pending); err != nil || pending.CallId != call.ID || pending.ConnectionId != connection.Id || pending.Kind != "model.prepare" {
		t.Fatal("private call delivery", err)
	}
	cancel()
	for i := 0; i < cap(transport.requests); i++ {
		transport.requests <- struct{}{}
	}
	input, release := transport.inputs.Try(32 << 20)
	if !release {
		t.Fatal("fixture input reservation")
	}
	defer input()
	event, _ := protojson.Marshal(&v1.HostResponse{ConnectionId: connection.Id, CallId: call.ID, Sequence: 1, Kind: "done", Payload: []byte(`{}`)})
	response = request("/v1/host/calls/"+call.ID+"/events", testToken, "", event)
	if response.Code != 200 {
		t.Fatal("host response blocked by ordinary admission", response.Code, response.Body.String())
	}
	if _, err := call.Next(t.Context()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cap(transport.requests); i++ {
		<-transport.requests
	}
}

func TestHostDisabledAndInvalidProtocol(t *testing.T) {
	f := newFixture(t, nil)
	if _, err := f.api.RegisterHost(t.Context(), &v1.HostRegistration{}); err == nil {
		t.Fatal("disabled host accepted")
	}
	f.api.Host = host.New()
	defer f.api.Host.Close()
	body, _ := json.Marshal(host.Registration{Protocol: "unknown", App: "test", Version: "v1"})
	if _, err := f.api.RegisterHost(context.Background(), &v1.HostRegistration{RegistrationJson: body}); err == nil {
		t.Fatal("unknown protocol accepted")
	}
}
