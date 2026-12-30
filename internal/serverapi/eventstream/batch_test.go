// Purpose: Keep SSE framing ordered while flushing the first frame and bounded event batches.
// Pattern: Deterministic streaming transport regression tests.
// Usage: go test ./internal/serverapi/eventstream -run TestBatch.
// Related: internal/serverapi/eventstream/writer.go, internal/serverapi/eventstream/batch.go.
package eventstream

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func newStream(t *testing.T) (*httptest.ResponseRecorder, *Writer) {
	t.Helper()
	out := httptest.NewRecorder()
	writer, err := New(out)
	if err != nil {
		t.Fatal(err)
	}
	out.Flushed = false
	return out, writer
}

func TestBatchPreservesFramesAndFirstDelivery(t *testing.T) {
	out, writer := newStream(t)
	if err := writer.Batch(func() error {
		for i := range 3 {
			if err := writer.Send("delta", "cursor", []byte(`{"text":"hello"}`)); err != nil {
				return err
			}
			if out.Flushed != (i == 0) {
				t.Fatalf("frame %d: first frame was delayed or following frames were flushed separately", i)
			}
			out.Flushed = false
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !out.Flushed || out.Body.String() != strings.Repeat("event: delta\nid: cursor\ndata: {\"text\":\"hello\"}\n\n", 3) {
		t.Fatal("batch lost frames", out.Body.String())
	}
}

func TestBatchFlushesAtTheByteBound(t *testing.T) {
	out, writer := newStream(t)
	if err := writer.Send("", "", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	out.Flushed = false
	if err := writer.Batch(func() error {
		if err := writer.Send("delta", "", []byte(strings.Repeat("x", 64<<10))); err != nil {
			return err
		}
		if !out.Flushed {
			t.Fatal("full batch was not delivered before the producer returned")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBatchDoesNotRetryAfterProducerFailure(t *testing.T) {
	out, writer := newStream(t)
	if err := writer.Send("", "", []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	out.Flushed = false
	want := errors.New("producer failed")
	err := writer.Batch(func() error {
		if err := writer.Send("", "", []byte(`{"before":true}`)); err != nil {
			return err
		}
		return want
	})
	if !errors.Is(err, want) || out.Flushed || strings.Count(out.Body.String(), "before") != 1 {
		t.Fatal("failed producer was retried or flushed", err)
	}
	if err := writer.Send("error", "", []byte(`{"error":"failed"}`)); err != nil {
		t.Fatal(err)
	}
	if !out.Flushed {
		t.Fatal("batch mode survived failure")
	}
}
