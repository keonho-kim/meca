//go:build !tui && !server

// Purpose: Drive real team work declarations and final reporting without credentials or paid inference.
// Pattern: Deterministic native-tool provider fixture.
// Usage: The browser fixture selects this script for TEAM_PRESENTATION_FIXTURE requests.
// Related: cmd/meca/ui_provider_test.go, webui/e2e/team/team-presentation.cross.spec.ts.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type uiFixtureMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

func stringMustMessages(messages []uiFixtureMessage) string {
	var text strings.Builder
	for _, m := range messages {
		text.Write(m.Content)
	}
	return text.String()
}

func uiBoardCall(w http.ResponseWriter, id, code string) {
	args, _ := json.Marshal(map[string]string{"code": code})
	uiSwarmCall(w, id, "codemode", string(args))
}

// Let one child finish, then report progress while another survives reload.
func uiSwarmReply(w http.ResponseWriter, first bool, messages []uiFixtureMessage) {
	args := `{"tasks":[{"mode":"single","objective":"Inspect the API. Verify routes HOLD_FIXTURE\n\n` + strings.Repeat("가", 3000) + `\n\nEnd of assignment"},{"mode":"single","objective":"Review the tests"}]}`
	name := "delegate"
	if !first {
		name, args = "wait", "{}"
		context := stringMustMessages(messages)
		if strings.Contains(context, "Routes ready") && !strings.Contains(context, "contract-revision-42") {
			uiBoardCall(w, "read", `return history.search("Routes ready").items[0].read().content`)
			return
		}
		if strings.Contains(context, "contract-revision-42") {
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Parent received the route contract."},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
			return
		}
		// Admission is not completion. Wait silently until the first actual report.
		last := messages[len(messages)-1]
		if (last.Role == "tool" || last.Role == "user") && strings.Contains(string(last.Content), "completed") {
			fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"Tests checked. Other checks are running."}}]}`+"\n\n")
		}
	}
	uiSwarmCall(w, name, name, args)
}

func uiSwarmCall(w http.ResponseWriter, id, name, args string) {
	call := map[string]any{"index": 0, "id": "fixture-swarm-" + id, "type": "function", "function": map[string]string{"name": name, "arguments": args}}
	data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{call}}, "finish_reason": "tool_calls"}}})
	fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
}

func uiTeamPresentationReply(w http.ResponseWriter, messages []uiFixtureMessage) {
	w.Header().Set("Content-Type", "text/event-stream")
	work, report := false, false
	for _, m := range messages {
		if m.Role == "tool" {
			work = work || strings.Contains(string(m.Content), "acquired")
			report = report || strings.Contains(string(m.Content), "report_required")
		}
	}
	delta := map[string]any{}
	reason := "tool_calls"
	name, arguments := "work", `{"action":"claim","summary":"TEAM_WORK_PROSE_CANARY: I own API verification.","paths":[],"contract":"TEAM_CONTRACT_CANARY: Preserve typed completion statistics."}`
	if work {
		name, arguments = "team", `{"action":"leave","message":"TEAM_PUBLIC_MESSAGE_CANARY: Contribution ready."}`
	}
	if report {
		delta["content"] = "TEAM_FINAL_RESPONSE_CANARY: All checks finished."
		reason = "stop"
	} else {
		code, _ := json.Marshal(map[string]string{"code": "return await tools." + name + "(" + arguments + ");"})
		delta["tool_calls"] = []any{map[string]any{"index": 0, "id": "fixture-" + name, "type": "function", "function": map[string]string{"name": "codemode", "arguments": string(code)}}}
	}
	data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": delta, "finish_reason": reason}}})
	fmt.Fprintf(w, "data: %s\n\n", data)
	fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":32,\"completion_tokens\":16}}\n\ndata: [DONE]\n\n")
	_ = http.NewResponseController(w).Flush()
}
