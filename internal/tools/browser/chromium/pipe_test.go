// Purpose: Deliver fragmented browser messages exactly once and fail on a broken stream.
// Pattern: In-memory DevTools frames using the production stream reader.
// Usage: Run go test ./internal/tools/browser/chromium -run TestFrameBoundary.
// Related: internal/tools/browser/chromium/pipe.go, internal/tools/browser/chromium/render.go.
package chromium

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestFrameBoundary(t *testing.T) {
	large := strings.Repeat("한글", 10000)
	r := bufio.NewReaderSize(strings.NewReader(large+"\x00done\x00truncated"), 1024)
	var scratch []byte
	for _, want := range []string{large, "done"} {
		got, err := readFrame(r, &scratch)
		if err != nil || string(got) != want {
			t.Fatal("bad browser frame", len(got), err)
		}
	}
	if data, err := readFrame(r, &scratch); !errors.Is(err, io.EOF) || len(data) != 0 {
		t.Fatal("partial command response accepted")
	}
	// The framing byte occupies part of the same receive budget.
	input := io.MultiReader(strings.NewReader(strings.Repeat("x", maxFrame)), bytes.NewReader([]byte{0}))
	r.Reset(input)
	if _, err := readFrame(r, &scratch); err == nil {
		t.Fatal("unbounded response accepted")
	}
}
