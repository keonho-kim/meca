// Purpose: Check cookie, storage, page and teardown isolation within one collaboration.
// Pattern: Opt-in same-origin concurrency scenario over the real pinned helper.
// Usage: Run with TestNativeBrowser using the same private browser fixture.
// Related: internal/tools/browser/group.go, internal/tools/browser/native_fixture_test.go.
package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestNativeGroup(t *testing.T) {
	t.Setenv("MECA_BROWSER_ISOLATION", "context")
	ctx := WithGroup(nativeTestContext(t))
	engine := NewEngine()
	defer engine.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<input id="entry">
 <button id="save" onclick="localStorage.saved=entry.value;document.cookie='value='+entry.value">Save</button>
 <button id="show" onclick="document.querySelector('output').textContent=localStorage.saved+' '+document.cookie">View</button>
 <output></output>`)
	}))
	defer server.Close()
	identityText := func(s string) string { return s }
	peers := []*Session{nativeSession(t, identityText), nativeSession(t, identityText)}
	for _, s := range peers {
		s.engine = engine
	}
	wave := func(list []*Session, action func(int, *Session)) {
		var wg sync.WaitGroup
		for i, s := range list {
			wg.Go(func() { action(i, s) })
		}
		wg.Wait()
	}
	run := func(s *Session, r Request) string {
		page, err := s.Run(ctx, r, s.Current())
		if err != nil {
			t.Error(err)
		}
		defer page.Close()
		return page.Text
	}
	wave(peers, func(i int, s *Session) {
		run(s, Request{Action: "open", URL: server.URL})
		run(s, Request{Action: "fill", Target: "#entry", Value: fmt.Sprint(i)})
		run(s, Request{Action: "click", Target: "#save"})
	})
	if t.Failed() {
		return
	}
	if peers[0].member.owner == nil || peers[0].member.owner != peers[1].member.owner {
		t.Fatal("no shared browser")
	}
	check := func(i int, s *Session) {
		run(s, Request{Action: "click", Target: "#show"})
		if got := run(s, Request{View: "text", Selector: "output"}); strings.TrimSpace(got) != fmt.Sprintf("%d value=%d", i, i) {
			t.Errorf("peer %d read %q", i, got)
		}
	}
	wave(peers, check)
	interrupted, cancel := context.WithCancel(ctx)
	cancel()
	if err := peers[0].Close(interrupted); err != nil {
		t.Fatal(err)
	}
	run(peers[1], Request{Action: "fill", Target: "#entry", Value: "2"})
	run(peers[1], Request{Action: "click", Target: "#save"})
	check(2, peers[1])
	run(peers[1], Request{Action: "close"})
	if ctx.Value(groupKey{}).(*group).host != nil {
		t.Fatal("last member retained browser")
	}
}
