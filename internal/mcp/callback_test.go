// Purpose: Exercise the MCP callback boundary without a live issuer or model.
// Pattern: Local round trips through the pending input and sampling channels.
// Usage: Run go test ./internal/mcp.
// Related: internal/mcp/auth.go, internal/mcp/interaction.go, internal/mcp/sampling.go.
package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/config/credentials"
)

func TestAuthorizationDestinations(t *testing.T) {
	r := New(t.TempDir(), t.TempDir(), &credentials.Vault{})
	defer r.Close()
	e := entry{Server: Server{Target: "https://example.org/mcp"}}
	for _, tc := range []struct {
		p  profile
		ok bool
	}{
		{profile{Auth: "oauth"}, true},
		{profile{Auth: "oauth", ClientID: "test", Issuer: "https://auth.example.org/tenant", Secret: "local-private"}, true},
		{profile{Auth: "client_credentials", ClientID: "test", Issuer: "https://auth.example.org", Secret: "local-private"}, true},
		{profile{Auth: "oauth", ClientID: "test", Issuer: "https://user@auth.example.org"}, false},
		{profile{Auth: "oauth", MetadataURL: "http://example.org/doc"}, false},
		{profile{Auth: "oauth", Redirect: "http://127.0.0.1:0/callback"}, false},
		{profile{Auth: "enterprise", Issuer: "https://as.example.org", IdPIssuer: "https://idp.example.org/#fragment"}, false},
	} {
		data, err := json.Marshal(tc.p)
		if err != nil {
			t.Fatal(err)
		}
		handler, err := r.authorization(e, &connection{}, string(data))
		if (err == nil && handler != nil) != tc.ok {
			t.Errorf("%s expected accepted=%t: %v", tc.p.Auth, tc.ok, err)
		}
	}
}

func inputConnection(t *testing.T, ctx context.Context, r *Runtime) *connection {
	t.Helper()
	c := &connection{active: make(map[*inputClock]struct{})}
	_, end, err := r.begin(ctx, c, true, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	return c
}

func TestOAuthPendingAnswerIsBoundToRequest(t *testing.T) {
	r := New(t.TempDir(), t.TempDir(), nil)
	t.Cleanup(func() { _ = r.Close() })
	c := inputConnection(t, t.Context(), r)
	const redirect = "http://127.0.0.1:49152/callback"
	fetch := r.codeFetcher(entry{}, c, redirect)
	notified := make(chan struct{}, 2)
	r.SetInputHandler(func() { notified <- struct{}{} })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		result, err := fetch(ctx, &auth.AuthorizationArgs{URL: "https://id.example.org/auth?state=active"})
		if err == nil && (result.Code != "one" || result.State != "active") {
			t.Error("callback did not preserve the selected grant")
		}
		done <- err
	}()
	select {
	case <-notified:
	case err := <-done:
		t.Fatal(err)
	}
	pending, err := r.interact(Request{Action: "pending"})
	if err != nil || len(pending.([]question)) != 1 {
		t.Fatal("no callback", err)
	}
	id := pending.([]question)[0].ID
	submit := func(target string) error {
		raw, _ := json.Marshal(target)
		data, _ := json.Marshal(answer{ID: id, Action: "accept", Content: raw})
		_, err := r.interact(Request{Action: "respond", Params: data})
		return err
	}
	for _, target := range []string{redirect + "?code=one&state=previous", redirect + "?state=active&code=one&code=two", redirect + "2?state=active&code=one"} {
		if submit(target) == nil {
			t.Fatal("accepted a callback for a different request")
		}
	}
	valid := redirect + "?state=active&code=one"
	if err := submit(valid); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if submit(valid) == nil {
		t.Fatal("callback used twice")
	}
}

func TestSamplingUsesOnlyTheActiveCall(t *testing.T) {
	vault := &credentials.Vault{}
	const secret = "fixture-token-123456"
	if err := vault.Remember(secret); err != nil {
		t.Fatal(err)
	}
	r := New(t.TempDir(), t.TempDir(), vault)
	defer r.Close()
	c := &connection{active: make(map[*inputClock]struct{})}
	jobs := make(chan model.Sample, 1)
	ctx := model.WithSamples(t.Context(), jobs)
	//lint:ignore SA1019 Exercise the text sampling adapter for negotiated legacy MCP servers.
	params := &sdk.CreateMessageParams{MaxTokens: 10, SystemPrompt: "check " + secret, Messages: []*sdk.SamplingMessage{{Role: "user", Content: &sdk.TextContent{Text: secret}}}}
	if _, err := r.sample(ctx, c, params); err == nil {
		t.Fatal("no active call")
	}
	_, end, err := r.begin(ctx, c, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	done := make(chan error, 1)
	go func() {
		result, err := r.sample(ctx, c, params)
		if err == nil && result.Content.(*sdk.TextContent).Text != "reply [redacted]" {
			t.Error("unmasked reply")
		}
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatal("no sample", err)
	case job := <-jobs:
		if m := job.Request.Messages; len(m) != 2 || m[0].Content != "check [redacted]" || m[1].Content != "[redacted]" {
			t.Error("wrong sample context")
		}
		job.Reply <- model.SampleResult{Text: "reply " + secret, Model: "local"}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRegistrySuggestsOnlyUsablePublicServers(t *testing.T) {
	const listing = `{"servers":[{"server":{"name":"vendor/docs","remotes":[
		{"type":"streamable-http","url":"https://docs.example.org/mcp"},
		{"type":"streamable-http","url":"https://user@docs.example.org/mcp"},
		{"type":"streamable-http","url":"http://127.0.0.1:8100"},
		{"type":"stdio","url":"https://docs.example.org/other"}]}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			io.WriteString(w, listing)
		case "/partial":
			io.WriteString(w, listing+"{}")
		default:
			http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
		}
	}))
	defer server.Close()
	entries, err := searchRegistry(t.Context(), server.URL)
	if err != nil || len(entries) != 1 || entries[0].Name != "docs" || entries[0].Target != "https://docs.example.org/mcp" {
		t.Fatal("wrong public catalog", err)
	}
	for _, path := range []string{"/partial", "/redirect"} {
		if _, err := searchRegistry(t.Context(), server.URL+path); err == nil {
			t.Fatal("accepted incomplete or redirected metadata")
		}
	}
}
