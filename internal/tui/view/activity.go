// Purpose: Format run duration, compaction status and aggregate model throughput.
// Pattern: Pure presentation values.
// Usage: Session projects its worker state into every view through Activity.
// Related: internal/tui/view/tokens.go, internal/tui/view/input.go.
package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/locale"
)

type Activity struct {
	LastContext              *model.ContextMeasurement
	Swarm                    bool
	Language                 locale.Language
	MemoryUsage              string
	Elapsed                  time.Duration
	TPS, AverageTPS          *float64
	PendingUsage             int
	ReceivedBytes            int64
	Measuring                bool
	WaitingSince             time.Time
	Running, Compressing     bool
	PreparingTool, Executing bool
	Dots                     int
}

func (a Activity) Status() string {
	if a.Running {
		return a.Language.Text("RUNNING")
	}
	return a.Language.Text("IDLE")
}

func (a Activity) Label() string {
	label := a.Language.Text("STATUS") + " " + a.Status()
	if a.Swarm {
		label = "◆ SWARM · " + a.Status()
	}
	if a.Running {
		seconds := int64(max(0, a.Elapsed) / time.Second)
		label += fmt.Sprintf(" %02d : %02d : %02d", seconds/3600, seconds/60%60, seconds%60)
	}
	if a.Swarm && a.Running && a.ReceivedBytes > 0 {
		if a.ReceivedBytes < 1024 {
			label += fmt.Sprintf(" · ↓ %d B", a.ReceivedBytes)
		} else {
			label += fmt.Sprintf(" · ↓ %.1f KiB", float64(a.ReceivedBytes)/1024)
		}
	}
	if a.Compressing || a.PreparingTool || a.Executing {
		label += " · " + a.indicatorLabel()
	}
	return label
}

func (a Activity) indicatorLabel() string {
	dots := strings.Repeat(".", max(1, min(3, a.Dots)))
	label := a.Language.Text("Compress Memory")
	if !a.Compressing {
		if a.PreparingTool {
			label = a.Language.Text("Preparing tool input")
		} else {
			label = a.Language.Text("Executing tool")
		}
	}
	return fmt.Sprintf("%s %-3s", label, dots)
}

func (a Activity) speedLabel() string {
	if a.TPS != nil {
		return a.Language.Format("TPS %.1f", *a.TPS)
	}
	if a.AverageTPS != nil {
		return a.Language.Text("Average") + a.Language.Format(" TPS %.1f", *a.AverageTPS)
	}
	if a.PendingUsage > 0 && a.WaitingSince.IsZero() {
		return a.Language.Text("Pending usage")
	}
	if !a.WaitingSince.IsZero() {
		return a.Language.Format("%s %ds", a.Language.Text("Waiting for output"), max(0, int(time.Since(a.WaitingSince).Seconds())))
	}
	if a.Measuring {
		return "TPS —"
	}
	return ""
}
