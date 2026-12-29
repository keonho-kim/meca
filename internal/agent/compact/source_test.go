// Purpose: Verify compaction preserves distinct records and skips duplicate observations.
// Pattern: Source selection tests.
// Usage: go test ./internal/agent/compact -run TestSource.
// Related: internal/agent/compact/source.go.
package compact

import (
	"strings"
	"testing"
)

func TestSourceDeduplicatesOnlyMatchingObservations(t *testing.T) {
	sources := sourceBuffer{limit: 1024}
	redact := func(s string) string { return strings.ReplaceAll(s, "private", "masked") }
	for _, record := range []Record{
		{Role: "observation", Text: "one status: private"},
		{Role: "observation", Text: "one status: masked"},
		{Role: "observation", Text: "two status: masked"},
		{Role: "user", Text: "Keep this constraint."},
		{Role: "user", Text: "Keep this constraint."},
	} {
		if err := sources.add(record, redact); err != nil {
			t.Fatal(err)
		}
	}
	var text strings.Builder
	for _, entry := range sources.packet() {
		text.Write(entry)
	}
	body := text.String()
	if strings.Contains(body, "private") || strings.Count(body, "one status: masked") != 1 || strings.Count(body, "two status: masked") != 1 || strings.Count(body, "Keep this constraint.") != 2 {
		t.Fatal(body)
	}
}

func TestRepeatedLookupsLeaveRoomForChangesAndDecisions(t *testing.T) {
	b := sourceBuffer{limit: 32768, optional: 16384}
	redact := func(s string) string { return s }
	add := func(role, body string) {
		t.Helper()
		if err := b.add(Record{Role: role, Text: body}, redact); err != nil {
			t.Fatal(err)
		}
	}
	add("outcome", "patched auth.go")
	add("assistant", strings.Repeat("decision ", 80)+"keep the middle contract"+strings.Repeat(" next", 150))
	for i := range 130 {
		add("observation", strings.Repeat("view", i+1))
	}
	input := b.memo("")
	if !strings.Contains(input, "patched auth.go") || !strings.Contains(input, "keep the middle contract") {
		t.Fatal("file changes or decisions displaced by redundant reads")
	}
}

func TestSourceDuplicateRespectsEviction(t *testing.T) {
	sources := sourceBuffer{limit: 512}
	redact := func(s string) string { return s }
	note := Record{Role: "observation", Text: strings.Repeat("a", 80)}
	for _, record := range []Record{
		{Role: "failure", Text: strings.Repeat("b", 200)},
		note,
		{Role: "observation", Text: strings.Repeat("x", 350)},
		note,
	} {
		if err := sources.add(record, redact); err != nil {
			t.Fatal(err)
		}
	}
	packet := sources.packet()
	if len(packet) == 0 || !strings.Contains(string(packet[len(packet)-1]), note.Text) {
		t.Fatal("new observation lost after the previous copy was evicted")
	}
}

func TestLongHistoryRetainsConstraintsDecisionsAndEffects(t *testing.T) {
	b := sourceBuffer{limit: 65536, optional: 8192}
	add := func(role, text string) {
		t.Helper()
		if err := b.add(Record{Role: role, Text: text}, func(s string) string { return s }); err != nil {
			t.Fatal(err)
		}
	}
	add("user", "preserve README")
	add("outcome", "changed main.go r4")
	add("assistant", "use the existing API")
	for i := range 12 {
		add("failure", strings.Repeat("diagnostic ", 120)+string(rune('a'+i)))
	}
	add("outcome", "latest test succeeded")
	if b.bytes > b.required+b.optional || b.omitted == 0 {
		t.Fatalf("unbounded source: %d", b.bytes)
	}
	var buf strings.Builder
	for _, entry := range b.packet() {
		buf.Write(entry)
	}
	for _, s := range []string{"preserve README", "main.go r4", "existing API", "diagnostic", "latest test succeeded"} {
		if !strings.Contains(buf.String(), s) {
			t.Fatal("missing", s)
		}
	}
}
