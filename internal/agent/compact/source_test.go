// Purpose: Verify compaction preserves distinct records and skips duplicate observations.
// Pattern: Source selection tests.
// Usage: go test ./internal/agent/compact -run TestSource.
// Related: internal/agent/compact/source.go.
package compact

import (
	"strings"
	"testing"
)

func TestSourceDuplicateConsumesOneEntry(t *testing.T) {
	sources := sourceBuffer{limit: 1 << 20}
	text := strings.Repeat("Same redacted observation.\n", 700)
	redact := func(string) string { return text }
	if err := sources.add(Record{Role: "observation", Text: "original one"}, redact); err != nil {
		t.Fatal(err)
	}
	duplicate := Record{Role: "observation", Text: "original two"}
	if err := sources.add(duplicate, redact); err != nil {
		t.Fatal(err)
	}
	if len(sources.packet()) != 1 || sources.omitted != 0 {
		t.Fatalf("entries=%d omitted=%d", sources.entries.Len(), sources.omitted)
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
	if sources.entries.Len() != 2 || !strings.Contains(string(sources.packet()[1]), note.Text) || sources.omitted != 2 {
		t.Fatalf("evicted observation was treated as a duplicate: entries=%d omitted=%d", sources.entries.Len(), sources.omitted)
	}
}

func TestSourceDuplicatesPreserveClippingAndUserRecords(t *testing.T) {
	sources := sourceBuffer{limit: 1024}
	redact := func(s string) string { return s }
	head, tail := strings.Repeat("<", 600), strings.Repeat(">", 600)
	for _, record := range []Record{
		{Role: "observation", Text: head + "different middle one" + tail},
		{Role: "observation", Text: head + "different middle two" + tail},
		{Role: "user", Text: "Keep this user constraint."},
		{Role: "user", Text: "Keep this user constraint."},
	} {
		if err := sources.add(record, redact); err != nil {
			t.Fatal(err)
		}
	}
	packet := sources.packet()
	if len(packet) != 3 || sources.omitted != 0 || string(packet[1]) != string(packet[2]) {
		t.Fatalf("clipping or user repetition changed: entries=%d omitted=%d", len(packet), sources.omitted)
	}
}

func TestSourceSameEndingDoesNotHideChanges(t *testing.T) {
	sources := sourceBuffer{limit: 1024}
	for _, text := range []string{"one status, same ending", "two status, same ending"} {
		if err := sources.add(Record{Role: "observation", Text: text}, func(s string) string { return s }); err != nil {
			t.Fatal(err)
		}
	}
	if sources.entries.Len() != 2 {
		t.Fatal("distinct sources with a common ending were collapsed")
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
	for i := range 80 {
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
