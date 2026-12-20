// Purpose: Verify a model sees each observed page once across decisions and restored history.
// Pattern: Scripted agent with browser page fixtures and a durable journal.
// Usage: go test ./internal/agent/run -run TestBrowserPage.
// Related: internal/agent/run/observation_pages.go, internal/agent/run/context_memory.go.
package run

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/local/catalogtest"
)

type pageTools struct{ *executor }

func (e pageTools) Definitions() []toolapi.Definition {
	return append(e.executor.Definitions(), catalogtest.Only(toolapi.BrowserInspect, toolapi.BrowserAction)...)

}
func containsPage(messages []modelapi.Message, text string) bool {
	for _, m := range messages {
		if m.Role == "tool" && strings.Contains(m.Content, text) {
			return true
		}
	}
	return false
}
func TestBrowserPageDeliveredOnce(t *testing.T) {
	page1 := `{"next_cursor":"page2","text":"first body"}`
	page2 := `{"text":"second body"}`
	g := &generator{replies: []string{codeCall(`await tools.browser({action:"text"})`), codeCall(`await tools.browser({action:"more",cursor:"page2"})`), "done"}}
	e := &executor{outcomes: []toolapi.Result{{Content: []byte(page1)}, {Content: []byte(page2)}}}
	j := &journal{}
	r := fixture(g, e, j)
	r.Tools = pageTools{e}
	r.RedactionVersion = func() int { return 0 }
	if _, err := r.Run(t.Context(), "Inspect", emit); err != nil {
		t.Fatal(err)
	}
	if len(g.requests) != 3 || !containsPage(g.requests[1].Messages, "first body") || containsPage(g.requests[2].Messages, "first body") || !containsPage(g.requests[2].Messages, "second body") {
		t.Fatal("page acknowledgement broke delivery")
	}
	if !containsPage(j.messages, "first body") || !containsPage(j.messages, "second body") {
		t.Fatal("original evidence lost")
	}
	g.replies = append(g.replies, "done again")
	if _, err := r.Run(t.Context(), "Continue", emit); err != nil {
		t.Fatal(err)
	}
	restored := g.requests[len(g.requests)-1]
	if containsPage(restored.Messages, "first body") || containsPage(restored.Messages, "second body") {
		t.Fatal("consumed page rehydrated into model request")
	}
}

func TestBrowserPageUnacknowledgedOnIncompleteReply(t *testing.T) {
	s := &execution{context: contextState{messages: []modelapi.Message{
		{Role: "tool", ToolName: toolapi.BrowserInspect, Content: `{"next_cursor":"id","text":"pending page"}`, TransientObservation: true},
		{Role: "assistant", Incomplete: true, Content: "partial"},
	}}}
	s.restoreObservationReads()
	if !containsPage(s.context.messages, "pending page") {
		t.Fatal("interrupted generation consumed unread page")
	}
}

func TestBrowserScreenshotDeliveredOnce(t *testing.T) {
	images := []media.Image{{Data: []byte("pixels")}}
	shot := modelapi.Message{Role: "tool", ToolName: "codemode", Content: "screenshot", Images: images}
	run := codeExecution{paged: true, sources: []string{toolapi.HistoryCall(7)}}
	run.projectResult(&shot, nil, "needs_model", nil)
	s := &execution{context: contextState{messages: []modelapi.Message{
		{Role: "user", Images: images},
		{Role: "tool", ToolName: "view_image", Images: images},
		shot,
	}}}
	s.acknowledgeObservations(len(s.context.messages))
	if m := s.context.messages[2]; len(m.Images) != 0 || m.TransientObservation || m.Content != `{"read":true,"saved_outputs":["await tools.history({action:'read',ref:'r7'})"]}` {
		t.Fatal("delivered browser screenshot still occupies model context")
	}
	if len(s.context.messages[0].Images) != 1 || len(s.context.messages[1].Images) != 1 {
		t.Fatal("browser acknowledgement affected other vision inputs")
	}
}

func TestSelectedFindingsSurviveFollowupCalls(t *testing.T) {
	g := &generator{replies: []string{
		codeCall(`const {value}=await tools.browser({action:"text"}); return value.text?.split(" ")[0]`),
		codeCall(`const {value}=await tools.browser({action:"text"}); console.log(value.text)`),
		codeCall(`await tools.browser({action:"close"})`),
		"done",
	}}
	e := &executor{outcomes: []toolapi.Result{{Content: []byte(`{"content":"north ignored"}`)}, {Content: []byte(`{"content":"south"}`)}, {Content: []byte(`{}`)}}}
	r := fixture(g, e, &journal{})
	r.Tools = pageTools{e}
	if _, err := r.Run(t.Context(), "compare", emit); err != nil {
		t.Fatal(err)
	}
	last := g.requests[len(g.requests)-1].Messages
	if !containsPage(last, "north") || !containsPage(last, "south") || containsPage(last, "ignored") {
		t.Fatal("lost selected evidence or repeated raw content")
	}
}
