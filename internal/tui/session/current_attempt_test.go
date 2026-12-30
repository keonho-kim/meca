// Purpose: Verify the header displays the active attempt, first-output wait and honest rate availability.
// Pattern: Virtual terminal measurement projection.
// Usage: go test ./internal/tui/session -run TestCurrentAttemptHeader.
// Related: internal/tui/session/tokens.go, internal/tui/view/tokens.go.
package session

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
)

func TestCurrentAttemptHeader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := screenFixture(t)
		a.chat.meter = usage.New(time.Now())
		call := a.chat.meter.Begin()
		time.Sleep(4 * time.Second)
		a.render()
		if line := screenLine(a.screen, 0, 80); !strings.Contains(line, "첫 출력 대기 4") {
			t.Fatal(line)
		}
		call.Observe(nil, record.ModelActivity{FirstOutput: time.Now()})
		time.Sleep(time.Second)
		a.render()
		if line := screenLine(a.screen, 0, 80); !strings.Contains(line, "사용량 확인 중") {
			t.Fatal(line)
		}
		call.Finish(0)
	})
}
