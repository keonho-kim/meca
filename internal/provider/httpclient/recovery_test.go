// Purpose: Verify large streams, retry reset events and explicit provider errors after recovery attempts.
// Pattern: HTTP contract tests.
// Usage: go test ./internal/provider/httpclient -run TestRecovery.
// Related: internal/provider/transport/retry.go, internal/provider/protocol/stream.go.
package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func recoveryRequest() modelapi.Request {
	return modelapi.Request{ModelID: "alias", MaxOutput: 32, Messages: []modelapi.Message{{Role: "user", Content: "hello"}}}
}

func TestRecoveryStreamHasNoAggregateTransportLimit(t *testing.T) {
	client := mockClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		line := ":" + strings.Repeat("heartbeat", 1000) + "\n\n"
		for range 1100 {
			fmt.Fprint(w, line)
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\ndata: [DONE]\n\n")
	})
	var answer string
	err := client.Generate(context.Background(), recoveryRequest(), func(e modelapi.Event) error { answer += e.Delta; return nil })
	if err != nil || answer != "hello" {
		t.Fatalf("answer=%q err=%v", answer, err)
	}
}

func TestRecoveryStreamAcceptsLargeFrame(t *testing.T) {
	reply := strings.Repeat("x", 2*1024*1024)
	client := mockClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"%s\"}}]}\n\ndata: [DONE]\n\n", reply)
	})
	size := 0
	err := client.Generate(context.Background(), recoveryRequest(), func(e modelapi.Event) error {
		if e.Retry != nil {
			t.Error("valid large frame retried")
		}
		size += len(e.Delta)
		return nil
	})
	if err != nil || size != len(reply) {
		t.Fatalf("size=%d err=%v", size, err)
	}
}

func TestRecoveryRetriesInterruptedStream(t *testing.T) {
	for _, tc := range []struct{ name, delta, partial string }{
		{"before output", "\"role\":\"assistant\"", ""},
		{"after output", "\"content\":\"unfinished\"", "unfinished"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls, retries := 0, 0
				client := bufferedClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/event-stream")
					calls++
					if calls == 1 {
						fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{%s}}]}\n\n", tc.delta)
						return
					}
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"recovered\"}}]}\n\ndata: [DONE]\n\n")
				})
				answer := ""
				err := client.Generate(t.Context(), recoveryRequest(), func(e modelapi.Event) error {
					if e.Retry != nil {
						if answer != tc.partial {
							t.Errorf("received %q before retry", answer)
						}
						retries++
						answer = ""
					}
					answer += e.Delta
					return nil
				})
				if err != nil || answer != "recovered" || retries != 1 || calls != 2 {
					t.Fatalf("answer=%q retries=%d calls=%d err=%v", answer, retries, calls, err)
				}
			})
		})
	}
}

type failingCloseBody struct{ io.Reader }

func (failingCloseBody) Close() error { return io.ErrUnexpectedEOF }

func TestRecoveryCompletedReplySurvivesBodyCloseFailure(t *testing.T) {
	client := idleClient(t)
	requests, completions := 0, 0
	client.transport.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		stream := strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\ndata: [DONE]\n\n")
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       failingCloseBody{stream},
		}, nil
	})
	err := client.Generate(t.Context(), recoveryRequest(), func(e modelapi.Event) error {
		if e.Retry != nil {
			t.Fatal("completed output was eligible for another request")
		}
		if e.Done {
			completions++
		}
		return nil
	})
	if err != nil || requests != 1 || completions != 1 {
		t.Fatalf("requests=%d completions=%d err=%v", requests, completions, err)
	}
}

func TestRecoveryPermanentFailureReturnsSanitizedCause(t *testing.T) {
	var calls atomic.Int32
	client := mockClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"code":"invalid_api_key","message":"bad credential test-secret"}}`)
	})
	err := client.Generate(context.Background(), recoveryRequest(), func(modelapi.Event) error { return nil })
	if err == nil || calls.Load() != 1 || !strings.Contains(err.Error(), "1 attempts") || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "invalid_api_key") || strings.Contains(err.Error(), "test-secret") {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := client.Generate(ctx, recoveryRequest(), func(modelapi.Event) error { return nil }); !errors.Is(err, context.Canceled) || calls.Load() != 1 {
		t.Fatalf("cancel retried: calls=%d err=%v", calls.Load(), err)
	}
}

func TestRecoveryReadsUsageAfterOutputLimit(t *testing.T) {
	client := mockClient(t, connection.LiteLLM, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"},\"finish_reason\":\"length\"}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":32}}\n\ndata: [DONE]\n\n")
	})
	var latest *modelapi.TokenUsage
	retries := 0
	err := client.Generate(context.Background(), recoveryRequest(), func(e modelapi.Event) error {
		if e.Usage != nil {
			latest = e.Usage
		}
		if e.Retry != nil {
			if latest == nil || latest.Output != 32 {
				t.Error("retry began before final usage was received")
			}
			latest = nil
			retries++
		}
		return nil
	})
	if err == nil || retries != 0 || latest == nil || latest.Output != 32 || !strings.Contains(err.Error(), "output token limit") {
		t.Fatalf("usage=%+v retries=%d err=%v", latest, retries, err)
	}
}

func TestRecoveryMetadataUsesFreshDecode(t *testing.T) {
	var calls atomic.Int32
	client := mockClient(t, connection.SGLang, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			fmt.Fprint(w, `{"model_path":"Qwen/Qwen3.8-27B","served_model_name":42}`)
			return
		}
		fmt.Fprint(w, `{"served_model_name":"alias","model_type":"qwen"}`)
	})
	report, err := catalogFor(client).Identify(context.Background(), "alias")
	if err != nil || report.Unavailable || len(report.Originals()) != 0 || calls.Load() != 2 {
		t.Fatalf("report=%+v calls=%d err=%v", report, calls.Load(), err)
	}
}

func TestRecoveryStreamHasNoAggregateTextLimit(t *testing.T) {
	client := mockClient(t, connection.VLLM, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		text := strings.Repeat("x", 128*1024)
		for range 40 {
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"%s\"}}]}\n\n", text)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	bytes := 0
	err := client.Generate(context.Background(), recoveryRequest(), func(e modelapi.Event) error { bytes += len(e.Delta); return nil })
	if err != nil || bytes != 5*1024*1024 {
		t.Fatalf("decoded bytes=%d err=%v", bytes, err)
	}
}
