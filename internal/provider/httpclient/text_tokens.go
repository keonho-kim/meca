// Purpose: Compare model text token counts through LM Studio's bounded SDK RPC protocol.
// Pattern: Read-only tokenizer adapter.
// Usage: The opt-in contexteval command measures candidates without generation.
// Related: scripts/contexteval/evaluate.go, internal/provider/transport/transport.go.
package httpclient

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

// CompareTextTokens uses the existing configured origin and credentials only.
// The socket belongs to this comparison and is closed on every exit path.
// Protocol: lmstudio-ai/lmstudio-js, llmBackendInterface and AuthenticatedWsClientTransport.
func (c *Client) CompareTextTokens(ctx context.Context, model, before, after string) (int, int, error) {
	if c.connection.Kind != connection.LMStudio || len(before) > 1<<20 || len(after) > 1<<20 || len(model) == 0 || len(model) > 512 {
		return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
	}
	base := strings.TrimSuffix(c.connection.APIBase(), "/v1")
	request, err := c.transport.NewRequest(ctx, http.MethodGet, base+"/llm", nil)
	if err != nil {
		return 0, 0, err
	}
	identifier, passkey := rand.Text(), rand.Text()
	if key := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer "); key != "" {
		if !strings.HasPrefix(key, "sk-lm-") {
			return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
		}
		var ok bool
		identifier, passkey, ok = strings.Cut(strings.TrimPrefix(key, "sk-lm-"), ":")
		if !ok || len(identifier) != 8 || len(passkey) != 20 {
			return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
		}
	}
	request.URL.Scheme = strings.Replace(request.URL.Scheme, "http", "ws", 1)
	socket, response, err := websocket.Dial(ctx, request.URL.String(), &websocket.DialOptions{HTTPClient: c.transport.HTTP})
	if err != nil {
		if response != nil && response.Body != nil {
			response.Body.Close()
		}
		return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
	}
	defer socket.CloseNow()
	socket.SetReadLimit(8192)
	if err := wsjson.Write(ctx, socket, map[string]any{"authVersion": 1, "clientIdentifier": identifier, "clientPasskey": passkey}); err != nil {
		return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
	}
	var auth struct{ Success bool }
	if wsjson.Read(ctx, socket, &auth) != nil || !auth.Success {
		return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
	}
	// Both RPCs are independent. Send them before reading so one network round
	// trip covers their responses; call IDs accept either completion order.
	for i, text := range []string{before, after} {
		packet := map[string]any{
			"type": "rpcCall", "endpoint": "countTokens", "callId": i + 1,
			"parameter": map[string]any{"specifier": map[string]any{"type": "query", "query": map[string]string{"identifier": model}}, "inputString": text},
		}
		if wsjson.Write(ctx, socket, packet) != nil {
			return 0, 0, faults.Errorf(diag.TextTokensUnavailable)
		}
	}
	counts, seen := [2]int{}, [2]bool{}
	for range 2 {
		var reply struct {
			Type   string
			CallID int
			Result json.RawMessage
		}
		if wsjson.Read(ctx, socket, &reply) != nil || reply.Type != "rpcResult" || reply.CallID < 1 || reply.CallID > 2 || seen[reply.CallID-1] {
			return 0, 0, faults.Errorf(diag.TextTokensInvalidReply)
		}
		var result struct {
			TokenCount *int `json:"tokenCount"`
		}
		if json.Unmarshal(reply.Result, &result) != nil || result.TokenCount == nil || *result.TokenCount < 0 || *result.TokenCount > 4<<20 {
			return 0, 0, faults.Errorf(diag.TextTokensInvalidReply)
		}
		counts[reply.CallID-1], seen[reply.CallID-1] = *result.TokenCount, true
	}
	return counts[0], counts[1], nil
}
