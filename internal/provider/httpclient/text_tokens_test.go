// Purpose: Verify authenticated tokenizer RPCs, bounded failures and joined cancellation.
// Pattern: Local WebSocket adapter contract tests.
// Usage: go test ./internal/provider/httpclient -run TestTextTokens.
// Related: internal/provider/httpclient/text_tokens.go, internal/agent/run/context_representation_test.go.
package httpclient

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestTextTokensAuthenticatedComparison(t *testing.T) {
	client := serveProvider(t, connection.LMStudio, "sk-lm-abcdefgh:"+strings.Repeat("x", 20), func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/llm" {
			t.Error("tokenizer changed origin or path", r.URL.Path)
		}
		socket, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer socket.CloseNow()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		var auth struct {
			AuthVersion                     int
			ClientIdentifier, ClientPasskey string
		}
		if err := wsjson.Read(ctx, socket, &auth); err != nil {
			t.Error(err)
			return
		}
		if auth.AuthVersion != 1 || auth.ClientIdentifier != "abcdefgh" || auth.ClientPasskey != strings.Repeat("x", 20) {
			t.Error("configured credentials not used")
		}
		if err := wsjson.Write(ctx, socket, map[string]bool{"success": true}); err != nil {
			t.Error(err)
			return
		}
		for i, expected := range []string{"long source", "shorter"} {
			var rpc struct {
				Type, Endpoint string
				CallID         int
				Parameter      struct {
					InputString string
					Specifier   struct {
						Type  string
						Query struct{ Identifier string }
					}
				}
			}
			if err := wsjson.Read(ctx, socket, &rpc); err != nil {
				t.Error(err)
				return
			}
			if rpc.Type != "rpcCall" || rpc.Endpoint != "countTokens" || rpc.CallID != i+1 || rpc.Parameter.InputString != expected || rpc.Parameter.Specifier.Type != "query" || rpc.Parameter.Specifier.Query.Identifier != "selected" {
				t.Error("wrong RPC", rpc)
			}
		}
		// Require pipelining and complete in reverse order. IDs, rather than arrival
		// order, must bind each measured count to its source.
		for i := 1; i >= 0; i-- {
			if err := wsjson.Write(ctx, socket, map[string]any{"type": "rpcResult", "callId": i + 1, "result": map[string]int{"tokenCount": 10 - i*4}}); err != nil {
				t.Error(err)
				return
			}
		}
	})
	before, after, err := client.CompareTextTokens(t.Context(), "selected", "long source", "shorter")
	if err != nil || before != 10 || after != 6 {
		t.Fatal(before, after, err)
	}
}

func TestTextTokensRejectsInvalidReplies(t *testing.T) {
	for _, failure := range []string{"auth", "identity", "missing", "negative", "oversized"} {
		t.Run(failure, func(t *testing.T) {
			client := serveProvider(t, connection.LMStudio, "", func(w http.ResponseWriter, r *http.Request) {
				socket, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer socket.CloseNow()
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				var value any
				if wsjson.Read(ctx, socket, &value) != nil {
					return
				}
				wsjson.Write(ctx, socket, map[string]bool{"success": failure != "auth"})
				if failure == "auth" || wsjson.Read(ctx, socket, &value) != nil {
					return
				}
				id, count := 1, 5
				if failure == "identity" {
					id = 9
				}
				if failure == "negative" {
					count = -1
				}
				if failure == "oversized" {
					count = 1 << 30
				}
				result := map[string]int{"tokenCount": count}
				if failure == "missing" {
					result = nil
				}
				wsjson.Write(ctx, socket, map[string]any{"type": "rpcResult", "callId": id, "result": result})
			})
			before, after, err := client.CompareTextTokens(t.Context(), "selected", "source", "candidate")
			if err == nil || before != 0 || after != 0 {
				t.Fatal("invalid result adopted", before, after, err)
			}
		})
	}
}

func TestTextTokensCancellationClosesSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	joined := make(chan struct{})
	client := serveProvider(t, connection.LMStudio, "", func(w http.ResponseWriter, r *http.Request) {
		defer close(joined)
		socket, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer socket.CloseNow()
		owned, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		var packet any
		if wsjson.Read(owned, socket, &packet) != nil {
			return
		}
		wsjson.Write(owned, socket, map[string]bool{"success": true})
		for range 2 {
			if wsjson.Read(owned, socket, &packet) != nil {
				return
			}
		}
		cancel()
		if wsjson.Read(owned, socket, &packet) == nil {
			t.Error("cancelled client left socket open")
		}
	})
	if _, _, err := client.CompareTextTokens(ctx, "selected", "source", "candidate"); err == nil {
		t.Fatal("cancellation ignored")
	}
	<-joined
}
