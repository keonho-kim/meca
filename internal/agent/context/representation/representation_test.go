// Purpose: Verify model representations preserve every JSON value and log byte.
// Pattern: Behavioral codec tests.
// Usage: go test ./internal/agent/context/representation.
// Related: internal/agent/context/representation/encode.go, internal/agent/context/representation/verify.go.
package representation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func tableFixture() string {
	var rows []string
	for i := range 64 {
		rows = append(rows, fmt.Sprintf(`{"file_path":"src/파일_%d.go","status":"passed","duration_ms":1.00,"identifier":12345678901234567890123,"note":null}`, i))
	}
	return `{"result":[` + strings.Join(rows, ",") + `]}`
}

func TestJSONWhitespaceKeepsArrayShapeAndAllValues(t *testing.T) {
	original := tableFixture()
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, []byte(original), "", "  "); err != nil {
		t.Fatal(err)
	}
	encoded := Encode(pretty.String())
	if encoded == pretty.String() || !json.Valid([]byte(encoded)) {
		t.Fatal("structured whitespace was not reduced")
	}
	if encoded != original {
		t.Fatal("JSON values or array shape changed")
	}
	if Encode(original) != original {
		t.Fatal("already compact array changed shape")
	}
}

func htmlFixture() string {
	text := strings.Repeat("<Panel enabled={a && b}>\"한글\"</Panel>\r\n", 100) + "literal \\u003c\\path\n\n"
	command, _ := json.Marshal(map[string]any{"id": "cmd", "status": "exited", "exit_code": 0, "stdout": text, "stderr": ""})
	return `{"result":` + string(command) + `}`
}

func TestHTMLEscapesKeepStandardJSONAndExactStrings(t *testing.T) {
	original := htmlFixture()
	candidate := Encode(original)
	if candidate == original || !json.Valid([]byte(candidate)) || !strings.Contains(candidate, "<Panel") {
		t.Fatal("HTML escaping was not removed inside standard JSON")
	}
	if !Equivalent(original, candidate) {
		t.Fatal("string, newline, Unicode or literal backslash changed")
	}
	var before, after struct{ Result struct{ Stdout string } }
	json.Unmarshal([]byte(original), &before)
	json.Unmarshal([]byte(candidate), &after)
	if before.Result.Stdout != after.Result.Stdout || !strings.Contains(after.Result.Stdout, `literal \u003c\path`) {
		t.Fatal("literal escape sequence was interpreted twice")
	}
}

func TestUnsafeAndUnprofitableInputsPassThrough(t *testing.T) {
	for _, original := range []string{
		"source code\n\n" + strings.Repeat("func foo() {}\n", 150),
		`{"status":"completed","result":{"id":1,"id":2,"text":"\u003c` + strings.Repeat("x", 1500) + `"}}`,
		strings.Replace(htmlFixture(), `{"result"`, `{"status":"error","result"`, 1),
		`{"status":"completed","result":"` + strings.Repeat(`code\n\n`, 200) + `"}`,
		strings.Repeat(" ", maxBytes+1),
		`{"status":"completed","result":{"id":1,"\u0069d":2,"text":"\u003c` + strings.Repeat("x", 1500) + `"}}`,
		`{"status":"completed","result":[` + strings.Repeat("0,", maxNodes) + `"\u003c"]}`,
		`{"status":"completed","result":` + strings.Repeat("[", maxDepth) + `"\u003c` + strings.Repeat("x", 1024) + `"` + strings.Repeat("]", maxDepth) + `}`,
	} {
		if Encode(original) != original {
			t.Fatalf("unsupported input changed: %.80s", original)
		}
	}
}

func TestEquivalentRequiresLexicalNumbersAndOrderedFields(t *testing.T) {
	for _, other := range []string{`{"a":1.0,"b":null}`, `{"b":null,"a":1}`, `{"a":1}`, `{"a":"1","b":null}`} {
		if Equivalent(`{"a":1,"b":null}`, other) {
			t.Fatal("different information compared equal", other)
		}
	}
	if !Equivalent(` { "s": "\u0061\n", "n": 1e3 } `, `{"s":"a\n","n":1e3}`) {
		t.Fatal("JSON whitespace or equivalent string escape changed the value")
	}
}

func TestJSONRejectsAmbiguityAndPreservesScalarLexemes(t *testing.T) {
	for _, scalar := range []string{`-0`, `1e0`, `1.00`, `99999999999999999999999999999`, `"a\\b\n\uD83D\uDE00"`, `false`, `null`} {
		row := `{"long_column_name":` + scalar + `,"second_column_name":"value"}`
		original := `{"status":"completed","result":[` + strings.TrimSuffix(strings.Repeat("          "+row+",\n", 32), ",\n") + `]}`
		candidate := Encode(original)
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(original)); err != nil {
			t.Fatal(err)
		}
		want := strings.ReplaceAll(compact.String(), `\uD83D\uDE00`, "😀")
		if candidate == original || candidate != want {
			t.Fatal("scalar changed", scalar)
		}
	}
	for _, invalid := range []string{`"\uD800"`, `"\uDC00"`, `"\uD800x"`, `"\uD800\u0061"`} {
		original := `{"status":"completed","result":[` + strings.TrimSuffix(strings.Repeat(`{"long_column_name":`+invalid+`,"second_column_name":0},`, 32), ",") + `]}`
		if Encode(original) != original {
			t.Fatal("lone surrogate transformed", invalid)
		}
	}
}

func FuzzRepresentation(f *testing.F) {
	f.Add(tableFixture())
	f.Add(htmlFixture())
	f.Add(`{"status":"completed","result":[{"a":null},{"b":false}]}`)
	f.Fuzz(func(t *testing.T, source string) {
		encoded := Encode(source)
		if encoded == source {
			return
		}
		if !json.Valid([]byte(encoded)) || !sameDecodedJSON(source, encoded) {
			t.Fatal("adopted representation lost information")
		}
	})
}

func FuzzJSONStrings(f *testing.F) {
	f.Add("<Panel a={x && y}>한글</Panel>\r\n\\u003c")
	f.Add("literal \\\"quoted\\\" \\path\n\n")
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 64<<10 {
			t.Skip()
		}
		value, _ := json.Marshal(text)
		source := `{"status":"completed","result":{"text":` + string(value) + `,"number":1.00},"padding":"` + strings.Repeat("z", 1024) + `"}`
		candidate := Encode(source)
		if !sameDecodedJSON(source, candidate) {
			t.Fatal("valid JSON string rewrite lost information")
		}
	})
}

// Use the separate value decoder, rather than Encode's token comparator, as
// the fuzz oracle. Exact ordering and number spellings have golden tests above.
func sameDecodedJSON(a, b string) bool {
	var left, right any
	x, y := json.NewDecoder(strings.NewReader(a)), json.NewDecoder(strings.NewReader(b))
	x.UseNumber()
	y.UseNumber()
	return x.Decode(&left) == nil && y.Decode(&right) == nil && reflect.DeepEqual(left, right)
}
