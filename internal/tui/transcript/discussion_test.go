// Purpose: Show public feedback with natural bilingual attribution and preserve literal work details.
// Pattern: Pure transcript contract tests.
// Usage: go test ./internal/tui/transcript -run TestPublicDiscussion.
// Related: internal/tui/transcript/team.go, internal/tui/locale/messages/en/messages.json.
package transcript

import (
	"strings"
	"testing"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/storage/history"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func TestPublicDiscussionUsesNaturalAttribution(t *testing.T) {
	event := runrecord.Event{Kind: "team_discussion", Agent: "Ren", Text: "기존 API는 423을 사용합니다.", Team: &runrecord.TeamNote{ReplyTo: 184, ReplyAuthor: "Hana", BasedOn: 190}}
	for _, tc := range []struct {
		language locale.Language
		header   string
	}{
		{locale.Korean, "**Ren** · ↩ 답장 → @Hana"}, {locale.English, "**Ren** · ↩ Reply → @Hana"},
	} {
		f := Formatter{Language: tc.language, Redact: func(text string) string { return text }}
		blocks := f.Event(event)
		if len(blocks) != 2 || blocks[0].Text != tc.header || blocks[1].Text != event.Text {
			t.Fatalf("unexpected public feedback: %+v", blocks)
		}
		restored := f.History([]history.Record{{Kind: "event", Event: event}})
		if len(restored) != 2 || restored[0].Text != blocks[0].Text || restored[1].Text != blocks[1].Text {
			t.Fatal("saved discussion and live attribution differ", restored)
		}
		if strings.Contains(blocks[0].Text, "184") || strings.Contains(blocks[0].Text, "업무 선언") {
			t.Fatal("internal identifiers or unnatural labels appeared in the header")
		}
	}
}

func TestDepartureNoticeDoesNotClaimSuccessfulCompletion(t *testing.T) {
	for _, tc := range []struct {
		language locale.Language
		want     string
	}{{locale.Korean, "Hana · 퇴장했습니다"}, {locale.English, "Hana · Left"}} {
		f := Formatter{Language: tc.language, Redact: func(s string) string { return s }}
		blocks := f.Event(runrecord.Event{Kind: "team_notice", Agent: "Hana", Text: "left"})
		if len(blocks) != 1 || blocks[0].Text != tc.want {
			t.Fatal("departure claimed completed work", blocks)
		}
	}
}

func TestPublicDiscussionWorkDetailsRemainVisible(t *testing.T) {
	f := Formatter{Redact: func(text string) string { return text }}
	event := runrecord.Event{Kind: "team_work", Agent: "Hana", Text: "로그인 오류를 구현합니다.", Team: &runrecord.TeamNote{Work: &runrecord.TeamWork{Revision: 1, Paths: []string{"src/auth"}, Contract: "잠긴 계정은 423"}}}
	blocks := f.Event(event)
	if len(blocks) != 2 || !strings.Contains(blocks[1].Text, "src/auth") || !strings.Contains(blocks[1].Text, "잠긴 계정은 423") {
		t.Fatal("public work announcement hid required details", blocks)
	}
}

func TestDiscussionRoutesAndForwarding(t *testing.T) {
	f := Formatter{Language: locale.English, Redact: func(s string) string { return s }}
	e := runrecord.Event{Kind: "team_discussion", Agent: "Ren", Text: "A public finding.", Team: &runrecord.TeamNote{
		ReplyTo: 3, ReplyAuthor: "Hana", Mentions: []string{"Ren", "Hana", "Joe"},
	}}
	header := f.Event(e)[0].Text
	if strings.Contains(header, "@Ren") || strings.Count(header, "@Hana") != 1 || !strings.Contains(header, "@Joe") {
		t.Fatal(header)
	}
	e.Team = &runrecord.TeamNote{Forward: 4, ForwardAuthor: "Mina", Mentions: []string{"Joe"}}
	header = f.Event(e)[0].Text
	if !strings.Contains(header, "@Mina") || !strings.Contains(header, "→ @Joe") {
		t.Fatal(header)
	}
}
