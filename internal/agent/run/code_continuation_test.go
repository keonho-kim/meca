// Purpose: Verify the terminal draft cannot execute until one valid continuation is complete.
// Pattern: Scripted model through real compiler, worker and file journal.
// Usage: Run the agent package tests without a live model.
// Related: internal/agent/run/code_continuation.go.
package run

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

type interruptedScript struct {
	step int
	bad  bool
}

func (*interruptedScript) Generate(context.Context, model.Request, func(model.Event) error) error {
	panic("unprepared")
}
func (m *interruptedScript) Prepare(_ context.Context, r model.Request) (model.PreparedGeneration, error) {
	const start = "const doc='doc';\nconst title='start';\nawait tools.io({action:'write',path:doc,content:ti"
	return model.PreparedGeneration{Budget: model.InputBudget{Window: 32768, InputTokens: 3000, OutputTokens: 1024}, Send: func(_ context.Context, send func(model.Event) error) error {
		m.step++
		switch m.step {
		case 1:
			return &model.OutputLimitError{Reason: "limit", TokenLimit: true, PartialTool: true, UnfinishedCode: start}
		case 2:
			if !strings.Contains(r.Messages[len(r.Messages)-2].Content, start) {
				panic("missing draft")
			}
			tail := "const title='start';\nawait tools.io({action:'write',path:doc,content:title+' end'})"
			if m.bad {
				tail = "await tools.io({action:'write',path:'doc',content:'wrong'})"
			}
			args, _ := json.Marshal(map[string]string{"code": tail})
			return send(model.Event{Done: true, Calls: []tool.Call{{ID: "continued", Name: "codemode", Arguments: args}}})
		default:
			return send(model.Event{Done: true, Delta: "ok"})
		}
	}}, nil
}
func TestUnfinishedCodeDoesNotPublishPartialChanges(t *testing.T) {
	for _, bad := range []bool{true, false} {
		r := historyRunner(t)
		root := r.ProjectRoot
		r.Generator = &interruptedScript{bad: bad}
		_, err := r.Run(t.Context(), "Create doc", emit)
		b, readErr := os.ReadFile(filepath.Join(root, "doc"))
		if bad {
			if err == nil || !os.IsNotExist(readErr) {
				t.Fatalf("unsafe join: %v %v", err, readErr)
			}
		} else if err != nil || string(b) != "start end" {
			t.Fatalf("continued: %v %q", err, b)
		}
	}
}
