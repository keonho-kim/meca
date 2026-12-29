// Purpose: Verify observation redaction and browser resource ownership.
// Pattern: Focused memory ownership and observation contract regressions.
// Usage: go test -race ./internal/tools/browser.
// Related: internal/tools/browser/results.go, internal/tools/browser/admission.go.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/keonho-kim/meca/internal/processmemory"
	browserruntime "github.com/keonho-kim/meca/internal/tools/browser/runtime"
)

func TestObservationReappliesChangedMask(t *testing.T) {
	version := 0
	s := New("", "", func(text string) string {
		if version > 0 && text == "body" {
			return "[redacted]"
		}
		return text
	}, func() int { return version }, nil)
	s.work = t.TempDir()
	raw := json.RawMessage(`{"text":"body"}`)
	for _, want := range []string{"body", "[redacted]"} {
		page, err := s.store(raw, 0)
		if err != nil || page.Text != want {
			t.Fatal("unexpected observation after mask change", page, err)
		}
		version++
	}
	empty, err := s.store(json.RawMessage(`{"text":""}`), 0)
	if err != nil || empty.Text != "" {
		t.Fatal("empty text replaced with JSON", empty, err)
	}
	if _, err := s.store(json.RawMessage(`{"text":42}`), 0); err == nil {
		t.Fatal("malformed text accepted")
	}
}

func TestBrowserAdmissionReleasesFailedStart(t *testing.T) {
	slots, err := browserCapacity()
	if err != nil {
		t.Fatal(err)
	}
	s := New("", "", func(text string) string { return text }, nil, nil)
	s.prepare = func(context.Context, string) (browserruntime.Paths, error) {
		return browserruntime.Paths{}, errors.New("fixture failure")
	}
	if err := s.start(t.Context()); err == nil {
		t.Fatal("expected failed start")
	}
	var releases []func()
	defer func() {
		for _, release := range releases {
			release()
		}
	}()
	for range slots.Limit() {
		release, err := slots.Acquire(t.Context(), nil, false)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	if _, err := slots.Acquire(t.Context(), nil, false); err == nil {
		t.Fatal("external browser admission unbounded")
	}
	releases[0]()
	releases[0]()
	release, err := slots.Acquire(t.Context(), nil, false)
	if err != nil {
		t.Fatal("capacity not reusable", err)
	}
	release()
}

func TestImageReservationSurvivesDeliveryUntilClose(t *testing.T) {
	lease := processmemory.NewPayloadLease()
	if err := lease.Resize(1024); err != nil {
		t.Fatal(err)
	}
	page := Page{Image: make([]byte, 1024), memory: lease}
	defer page.Close()
	blocker := processmemory.NewPayloadLease()
	defer blocker.Close()
	if err := blocker.Resize(int(processmemory.PayloadBytes)); err == nil {
		t.Fatal("image handoff was unaccounted")
	}
	page.Close()
	page.Close()
	if len(page.Image) != 0 {
		t.Fatal("closed image retained bytes")
	}
	if err := blocker.Resize(int(processmemory.PayloadBytes)); err != nil {
		t.Fatal(err)
	}
}
