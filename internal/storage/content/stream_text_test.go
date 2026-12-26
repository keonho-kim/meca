// Purpose: Verify bounded text streaming retains JSON and payload integrity across codec boundaries.
// Pattern: Content codec behavior tests.
// Usage: go test ./internal/storage/content -run TestStreamText.
// Related: internal/storage/content/stream_text.go, internal/storage/content/prefix_stream.go.
package content

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestStreamTextDecodesEscapesAcrossChunks(t *testing.T) {
	raw := []byte(`"` + strings.Repeat("a", (32<<10)-5) + `\uD83D\uDE00` + strings.Repeat(`\uD800`, 7000) + `\n끝"`)
	var want string
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	var encoder Codec
	defer encoder.Close()
	compressed, err := encoder.Encode(raw)
	if err != nil {
		t.Fatal(err)
	}
	var gzipBody bytes.Buffer
	zip := gzip.NewWriter(&gzipBody)
	if _, err := zip.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		codec int
		body  []byte
	}{
		{name: "plain", codec: 0, body: raw},
		{name: "gzip", codec: 1, body: gzipBody.Bytes()},
		{name: "zstd", codec: 2, body: compressed},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output strings.Builder
			maximum := 0
			err := StreamText(t.Context(), test.codec, len(raw), ID(raw), bytes.NewReader(test.body), false, nil, func(piece []byte) error {
				maximum = max(maximum, len(piece))
				_, err := output.Write(piece)
				return err
			})
			if err != nil || output.String() != want || maximum > 33<<10 {
				t.Fatalf("decoded stream: error=%v max-piece=%d equal=%t", err, maximum, output.String() == want)
			}
		})
	}
}

func TestStreamTextKeepsRunesAcrossAFullSegment(t *testing.T) {
	// The final rune used to fill the segment before its last two bytes arrived.
	want := strings.Repeat("a", (32<<10)+3) + "한" + strings.Repeat("\n\"\\끝", 1<<14)
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	err = StreamText(t.Context(), 0, len(raw), ID(raw), bytes.NewReader(raw), false, nil, func(piece []byte) error {
		_, err := got.Write(piece)
		return err
	})
	if err != nil || got.String() != want {
		t.Fatalf("multi-byte text incomplete: bytes=%d err=%v", got.Len(), err)
	}
}

func TestStreamTextRejectsChangedSourceAndCancellation(t *testing.T) {
	raw := []byte(`"saved text"`)
	if err := StreamText(t.Context(), 0, len(raw), ID([]byte(`"other"`)), bytes.NewReader(raw), false, nil, func([]byte) error { return nil }); err == nil {
		t.Fatal("changed digest accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := StreamText(ctx, 0, len(raw), ID(raw), bytes.NewReader(raw), false, nil, func([]byte) error { return nil }); err == nil {
		t.Fatal("canceled source accepted")
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	err := StreamText(ctx, 0, len(raw), ID(raw), bytes.NewReader(raw), false, nil, func([]byte) error {
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancellation during final delivery: %v", err)
	}
}

func TestStreamTextPreservesRawJSONPayload(t *testing.T) {
	raw := []byte(`{"saved":"` + strings.Repeat("x", (32<<10)-11) + `끝 original"}`)
	var output strings.Builder
	err := StreamText(t.Context(), 0, len(raw), ID(raw), bytes.NewReader(raw), true, nil, func(piece []byte) error {
		_, err := output.Write(piece)
		return err
	})
	if err != nil || output.String() != string(raw) {
		t.Fatalf("raw JSON stream: %q: %v", output.String(), err)
	}
}

type bytewiseTextReader struct{ remaining []byte }

func (r *bytewiseTextReader) Read(output []byte) (int, error) {
	if len(r.remaining) == 0 {
		return 0, io.EOF
	}
	output[0] = r.remaining[0]
	r.remaining = r.remaining[1:]
	return 1, nil
}

func TestStreamTextHandlesSingleByteSourceReads(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`"prefix\uD83D\uDE00\n끝\\suffix"`),
		[]byte(`  "quoted \"end\" and slash \\"  `),
		[]byte(`{"value":"` + strings.Repeat("x", 10) + `끝"}`),
	} {
		var output strings.Builder
		reader := &bytewiseTextReader{remaining: raw}
		isRaw := raw[0] == '{'
		err := StreamText(t.Context(), 0, len(raw), ID(raw), reader, isRaw, nil, func(piece []byte) error {
			_, err := output.Write(piece)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if isRaw && output.String() != string(raw) {
			t.Fatal("raw single-byte source changed")
		}
		if !isRaw {
			var want string
			if err := json.Unmarshal(raw, &want); err != nil || output.String() != want {
				t.Fatalf("quoted single-byte source changed: %v", err)
			}
		}
	}
}

func TestStreamTextRejectsMalformedStringsWithMatchingDigest(t *testing.T) {
	for _, raw := range []string{`not a string`, `"open`, `"bad\q"`, `"bad\u001"`, "\"control\t\"", `"first" "second"`} {
		body := []byte(raw)
		reader := &bytewiseTextReader{remaining: body}
		if err := StreamText(t.Context(), 0, len(body), ID(body), reader, false, nil, func([]byte) error { return nil }); err == nil {
			t.Fatalf("accepted invalid text %q", raw)
		}
	}
}
