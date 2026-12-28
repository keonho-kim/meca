// Purpose: Verify provider error classification and capacity evidence.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/provider/transport.
// Related: internal/provider/transport/errors.go, internal/provider/transport/transport.go, internal/provider/transport/output_rejection.go.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

func TestProviderErrorMessages(t *testing.T) {
	for _, body := range []string{
		`{"error":"context too large"}`,
		`{"error":{"message":"context too large","code":"context_length"}}`,
		`{"message":"context too large","code":400}`,
		`{"detail":"context too large"}`,
	} {
		if err := ParseError(400, []byte(body), ""); !strings.Contains(err.Error(), "context too large") {
			t.Fatalf("message lost: %v", err)
		}
	}
}

func TestContextCapacitySignalRequiresExplicitCode(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{`{"error":{"code":"context_length_exceeded","message":"too long"}}`, true},
		{`{"code":"context_window_exceeded","message":"too long"}`, true},
		{`{"error":{"code":"authentication_error","message":"context_length_exceeded"}}`, false},
		{`{"error":"context might be large"}`, false},
	} {
		var capacity *modelapi.ContextLimitError
		err := ParseError(400, []byte(tc.body), "")
		got := errors.As(err, &capacity)
		if got != tc.want {
			t.Fatalf("%s: %v", tc.body, err)
		}
	}
}

func TestLargeErrorPreservesCapacityClassification(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		if err := json.NewEncoder(w).Encode(map[string]any{"padding": strings.Repeat("x", 70*1024), "error": map[string]string{"code": "context_length_exceeded", "message": "too long"}}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	client := New("", "")
	defer client.Close()
	request, err := client.NewRequest(context.Background(), http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.SendOnce(request, time.Second)
	var capacity *modelapi.ContextLimitError
	if !errors.As(err, &capacity) {
		t.Fatalf("large error lost its type: %v", err)
	}
}

func TestRejectedOutputEvidence(t *testing.T) {
	const exact = "This model's maximum context length is 100 tokens. However, you requested 75 output tokens and your prompt contains 50 input tokens, for a total of 125 tokens."
	const lower = "You requested 75 output tokens and your prompt contains at least 50 input tokens for a total of at least 125 tokens."
	for _, tc := range []struct {
		status, sent int
		code, msg    string
		want         bool
	}{
		{400, 0, "", exact, true}, {400, 0, "", lower, false},
		{400, 75, "invalid_request_error", exact, true}, {422, 75, "context_length_exceeded", lower, true},
		{400, 74, "", lower, false}, {400, 75, "authentication_error", lower, false}, {401, 75, "", lower, false}, {503, 75, "", lower, false},
		{400, 75, "", "You requested 75 output tokens and your prompt contains 50 input tokens for a total of 126 tokens.", false},
		{400, 75, "", "Wrong tool arguments: " + lower, false},
	} {
		body, _ := json.Marshal(map[string]any{"error": map[string]string{"message": tc.msg, "code": tc.code}})
		evidence := OutputCapacityError(ParseError(tc.status, body, ""), tc.sent)
		ok := evidence != nil
		if ok != tc.want {
			t.Errorf("status=%d code=%q sent=%d matched=%t", tc.status, tc.code, tc.sent, ok)
		}
		if ok && (evidence.RequestedOutput != 75 || tc.msg == lower && evidence.Input != 0 || tc.msg == exact && (evidence.Capacity != 100 || evidence.Input != 50)) {
			t.Fatal(evidence)
		}
	}
}
