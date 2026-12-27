// Purpose: Verify coherent reusable work snapshots, bounded projections and complete underlying declarations.
// Pattern: State transition and concurrent projection tests.
// Usage: Team tests exercise projection invalidation without model or disk I/O.
// Related: internal/agent/team/work_context.go, internal/agent/team/contribution/context.go.
package team

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/identity"
	"github.com/keonho-kim/meca/internal/agent/team/contribution"
)

func TestOverviewStaysWithin256KiBAndPreservesRegisteredWork(t *testing.T) {
	r := testRoom(t)
	var lastPath string
	var lastMember string
	for i := range 16 {
		name := identity.Name(i)
		if i >= 2 {
			r.reserve(identity.Member{ID: name}, nil)
		}
		paths := make([]string, 64)
		for j := range paths {
			paths[j] = fmt.Sprintf("/project/%d/%s-%d", i, strings.Repeat("가", 110), j)
		}
		scope := contribution.Describe(contribution.Scope{
			Member: name, Summary: strings.Repeat("설명", 600), Contract: strings.Repeat("합의", 600), Paths: paths,
		})
		r.work.Commit(scope, int64(i+1))
		lastPath, lastMember = paths[len(paths)-1], name
	}
	peer := &Peer{ID: "Hana", room: r}
	text := peer.ContextObservations(nil).Text
	if len(text) > 256*1024 || !utf8.ValidString(text) || !strings.Contains(text, `tools.team({action:"members"})`) {
		t.Fatalf("overview is oversized or lacks its continuation guidance: %d bytes", len(text))
	}
	last := r.work.Scope(lastMember)
	if len(last.Paths) != 64 || last.Paths[len(last.Paths)-1] != lastPath {
		t.Fatal("overview budget changed the underlying claim")
	}
}

func TestWorkContextTracksMembershipAndReleasesReplacedText(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	p.SetWork("Implement API", []string{"/project/api"}, "", 0)
	first := p.ContextObservations(nil).Text
	if !strings.Contains(first, "Hana, Ren") || !strings.Contains(first, "Implement API") {
		t.Fatal(first)
	}
	r.reserve(identity.Member{ID: "Arjun"}, nil)
	second := p.ContextObservations(nil).Text
	if !strings.Contains(second, "Arjun") {
		t.Fatal("membership was stale", second)
	}
	if _, err := p.SetWork("Handoff complete", nil, "", 0); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.ContextObservations(nil).Text, "Implement API") || !strings.Contains(first, "Implement API") {
		t.Fatal("released work retained its cached text or mutated a previous request")
	}
}

func TestLongWorkRetainsOwnershipAndOriginalAcrossRevisions(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	body := strings.Repeat("상세 작업 근거 ", 1024)
	paths := make([]string, 8)
	for i := range paths {
		paths[i] = fmt.Sprintf("/project/%d/%s", i, strings.Repeat("a", 4000))
	}
	first, err := p.SetWork(body, paths, body, 0)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := p.SetWork(body, paths, body, 0); err != nil || same.Sequence != first.Sequence {
		t.Fatal("unchanged declaration republished", err)
	}
	changed, err := p.SetWork(body, paths, body+"new tail", 0)
	if err != nil || changed.Sequence == first.Sequence {
		t.Fatal("equal previews hid different declarations", err)
	}
	last := paths[len(paths)-1]
	if text := p.ContextObservations(nil).Text; !utf8.ValidString(text) || strings.Contains(text, last) || strings.Contains(text, body) {
		t.Fatal("repeated the full declaration")
	}
	page, err := p.Members(r.ctx, "")
	if err != nil || len(page.Members) == 0 {
		t.Fatal(err)
	}
	work := page.Members[0].Work
	if work == nil || !utf8.ValidString(work.Summary) || len(work.Summary) >= len(body) || len(work.Paths) != len(paths) {
		t.Fatal("member query lost ownership or retained full text")
	}
	if err := p.CheckWork([]string{last}); err != nil {
		t.Fatal("omitted path lost ownership", err)
	}
	messages, _, err := p.Messages(r.ctx, changed.Sequence, false, "")
	if err != nil || len(messages) != 1 || messages[0].Text != body || messages[0].Note.Work.Contract != body+"new tail" {
		t.Fatal("lost the original declaration", err)
	}
}

func TestConcurrentWorkProjectionAndContributionChanges(t *testing.T) {
	r := testRoom(t)
	p := &Peer{ID: "Hana", room: r}
	var workers sync.WaitGroup
	for range 3 {
		workers.Go(func() {
			for range 40 {
				if text := r.workSnapshot().view.fullOverview().Text; !strings.Contains(text, "Hana, Ren") {
					t.Error("mixed membership snapshot", text)
				}
			}
		})
	}
	for range 40 {
		if _, err := p.SetWork("API", []string{"/project/api"}, "", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := p.SetWork("Finished", nil, "", 0); err != nil {
			t.Fatal(err)
		}
	}
	workers.Wait()
}

func TestDepartingPeerDoesNotHoldReviewedChanges(t *testing.T) {
	r := testRoom(t)
	peer := &Peer{ID: "Hana", room: r}
	other := &Peer{ID: "Ren", room: r}
	if _, err := peer.SetWork("Inspect component", []string{"/project/component"}, "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := other.SetWork("Edit docs", []string{"/project/docs"}, "", 0); err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.active["Ren"].leaving = true
	r.mu.Unlock()
	observation, err := r.publish(channel.Message{From: "Hana", Text: "Changed component", Observation: true, ChangedPaths: []string{"/project/component/file.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.Inbox(r.ctx); err != nil {
		t.Fatal(err)
	}
	peer.BeginDecision()
	if err := r.work.Check("Ren", []string{"/project/docs/file.md"}, 0); err == nil {
		t.Fatal("a stale decision bypassed the fence for reclaimed changes")
	}
	if err := r.work.Check("Ren", []string{"/project/docs/file.md"}, observation.Sequence); err != nil {
		t.Fatal(err)
	}
}
