// Purpose: Verify exact table reconstruction and explicit lossy column labels.
// Pattern: Round trips with the embedded filter and opaque source values.
// Usage: go test ./internal/tools/rtk -run TestRows
// Related: internal/tools/rtk/columns.go, internal/tools/rtk/column_text.go.
package rtk

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/testfs"
)

func TestRowsPreserveValues(t *testing.T) {
	type row struct {
		Source string      `json:"source"`
		Price  json.Number `json:"price"`
		Index  int         `json:"index"`
		Label  string      `json:"label"`
		ID     uint64      `json:"id"`
	}
	var input []row
	for i := 0; i < 80; i++ {
		input = append(input, row{"same location", json.Number("42.0001"), i + 1, fmt.Sprintf("경로/음악과 자료/%q/문서-%05d.md", "상세", i*i), 9007199254740993 + uint64(i*i)})
	}
	raw, _ := json.Marshal(input)
	body := Rows(t.Context(), raw, "original").Body
	var out struct {
		Count   int `json:"rowCount"`
		Columns struct {
			Source struct{ Constant string }
			Price  struct{ Constant json.Number }
			Index  struct{ From, To, Step int }
			Label  struct {
				Prefix, Suffix string
				Values         []string
			}
			ID []uint64
		}
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Count != len(input) {
		t.Fatal("missing rows", err)
	}
	c := out.Columns
	if len(c.ID) != len(input) || len(c.Label.Values) != len(input) || c.Index.To != len(input) {
		t.Fatal("lost column values")
	}
	for i, original := range input {
		got := row{c.Source.Constant, c.Price.Constant, c.Index.From + i*c.Index.Step, c.Label.Prefix + c.Label.Values[i] + c.Label.Suffix, c.ID[i]}
		if got != original {
			t.Fatalf("row %d changed: %+v", i, got)
		}
	}
	// Never union mismatched fields, even if most rows repeat.
	differing := strings.Replace(string(raw), `"price"`, `"tax"`, 1)
	if Rows(t.Context(), []byte(differing), "original").Body != nil {
		t.Fatal("combined distinct shapes")
	}
}

func TestRowsRecoverableText(t *testing.T) {
	testfs.Home(t, t.TempDir())
	var in []string
	for n := 0; n < 80; n++ {
		in = append(in, fmt.Sprintf("%c/workspace/source/%06x-final.pdf", 'a'+n%4, n*137))
	}
	raw, _ := json.Marshal(in)
	short := Rows(t.Context(), raw, "receipt").Body
	var view struct {
		Count  int `json:"rowCount"`
		Values struct {
			Preview   string
			Truncated bool
		}
		Ref string `json:"saved_output"`
	}
	if err := json.Unmarshal(short, &view); err != nil || len(short) >= len(raw) || !view.Values.Truncated || view.Values.Preview == "" || view.Count != len(in) || view.Ref != "receipt" {
		t.Fatalf("incomplete RTK preview %v: %.140s", err, short)
	}
}
