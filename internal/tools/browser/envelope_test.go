// Purpose: Verify browser response content and strict envelope validation.
// Pattern: Parser contract regression with malformed and ambiguous inputs.
// Usage: go test ./internal/tools/browser -run TestResponseEnvelope.
// Related: internal/tools/browser/envelope.go.
package browser

import (
	"bytes"
	"testing"
)

func TestResponseEnvelope(t *testing.T) {
	for _, body := range []string{`{"success":true,"data":{"text":"hello"}}`, ` { "data" : {"text":"hello"}, "extra":[1,2], "success":true } `} {
		value, err := parseResponse([]byte(body))
		if err != nil || string(value.Data) != `{"text":"hello"}` {
			t.Fatal(value, err)
		}
	}
	for _, body := range []string{`[]`, `{"success":true}`, `{"success":true,"data":{}} {}`, `{"success":true,"success":false,"data":{}}`, `{"success":true,"data":{},"data":{}}`, `{"success":null,"data":{}}`, `{"success":true,"data":{"text":"unterminated}}`} {
		if _, err := parseResponse([]byte(body)); err == nil {
			t.Fatal("accepted invalid envelope", body)
		}
	}
}

func TestReadBatchEnvelope(t *testing.T) {
	if _, _, err := parseBatch([]byte(`[{"index":0,"success":true,"result":{}},{"index":1,"success":false,"error":"tab closed"}]`), true); err == nil {
		t.Fatal("lost post-action observation")
	}

	for _, body := range []string{
		`[{"index":0,"success":true,"result":{"url":"http://localhost"}},{"index":1,"success":true,"result":{"text":"ready"}}]`,
		`[{"index":0,"success":true,"result":{"url":"http://localhost"}},{"index":1,"success":false,"error":"absent"}]`,
		`[{"index":0,"success":false,"error":"closed"}]`,
	} {
		raw := []byte(body)
		value, address, err := parseBatch(raw, false)
		if err != nil || value.Success && (address != "http://localhost" || !bytes.Contains(value.Data, []byte("ready"))) {
			t.Fatal("invalid batch projection", address, err)
		}
	}
	for _, body := range []string{
		`[{"index":0,"success":true,"result":{"url":"http://localhost"}}]`,
		`[{"index":0,"success":true,"result":{"url":"http://localhost"}},{"index":0,"success":true,"result":{}}]`,
		`[{"index":0,"success":false,"error":"closed"},{"index":1,"success":true,"result":{}}]`,
		`[{"index":0,"success":false,"error":"closed"}]{}`,
	} {
		if _, _, err := parseBatch([]byte(body), false); err == nil {
			t.Fatal("accepted out-of-order or incomplete helper batch", body)
		}
	}
}
