// Purpose: Distinguish coordination from ordinary file, browser, shell and app work.
// Pattern: Bounded labels for distinct committed outcomes, independent of script text.
// Usage: The command ledger counts host outcomes, excluding redundant script wrappers.
// Related: internal/tools/codemode/actions.go, webui/src/pages/workspace/model/timeline/command-runs.ts.
package viewport

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/locale"
)

type commandKind uint8

const (
	execution commandKind = iota
	delegation
	resumption
	stopping
	waiting
	invitation
	coordination
	kindCount
)

func commandCategory(name string) commandKind {
	switch name {
	case "delegate":
		return delegation
	case "resume_task":
		return resumption
	case "stop":
		return stopping
	case "swarm_wait", "wait":
		return waiting
	case "add_team_member":
		return invitation
	case "discuss", "set_work", "finish_work":
		return coordination
	default:
		return execution
	}
}

var intentLabels = [kindCount]string{"Command actions", "Assign work", "Resume work", "Stop work", "Wait for work", "Invite peer", "Team coordination"}

func (c commandCounts) intent(lang locale.Language) string {
	var titles []string
	for kind, n := range c.actions {
		if n > 0 && kind != int(execution) {
			titles = append(titles, lang.Text(intentLabels[kind]))
		}
	}
	return strings.Join(titles, " · ")
}

// Delivery is performed by the script bridge independently of its host calls.
func independent(kind string) bool {
	switch kind {
	case "directed", "questionQueued", "messageQueued", "shared", "partialDelivery", "unavailable":
		return true
	}
	return false
}
func settled(kind string) bool { return kind == "stopped" || kind == "reports" || kind == "waitEnded" }
func priority(kind string) int {
	if settled(kind) {
		return 1
	}
	switch kind {
	case "nonzero", "claimHeld", "unavailable", "partialDelivery", "inviteUnavailable", "processInterrupted", "waitBlocked":
		return 0
	case "delegated", "assigned", "resumed", "stopRequested", "directed", "questionQueued", "shared", "invited", "awaiting", "resumeAccepted", "stopAccepted":
		return 1
	case "fileCreated", "fileUpdated", "directoryCreated":
		return 2
	}
	return 3
}
func (c commandCounts) coordination() bool {
	for k, n := range c.actions {
		if k != int(execution) && n > 0 {
			return true
		}
	}
	for e := range c.effects {
		if priority(e.Kind) == 1 || independent(e.Kind) {
			return true
		}
	}
	return false
}

func (c commandCounts) outcomes(lang locale.Language) []string {
	if len(c.effects) == 0 {
		return nil
	}
	effects := slices.SortedFunc(maps.Keys(c.effects), func(a, b tool.Effect) int {
		return cmp.Or(priority(a.Kind)-priority(b.Kind), strings.Compare(a.Kind, b.Kind), strings.Compare(a.Target, b.Target))
	})
	var labels []string
	for i, e := range effects {
		if i == 3 {
			labels = append(labels, lang.Format("effect_otherEffects", len(effects)-i))
			break
		}
		key := "effect_" + e.Kind
		text := lang.Text(key)
		if strings.Contains(text, "%s") {
			text = lang.Format(key, e.Target)
		} else if strings.Contains(text, "%d") {
			text = lang.Format(key, c.effects[e])
		}
		labels = append(labels, text)
	}
	return labels
}

func (c commandCounts) label(lang locale.Language) string {
	running, done, failed, interrupted, skipped := c.running, c.done, c.failed, c.interrupted, c.skipped
	if running+failed+interrupted+skipped == 0 {
		n := done
		for effect, times := range c.effects {
			if effect.Kind == "nonzero" {
				n += times
			}
		}
		if n > 1 {
			done = n
		}
	}
	var parts []string
	if running+done+failed+interrupted+skipped > 0 {
		var status []string
		title := c.intent(lang)
		singleControl := title != "" && running+done+failed+interrupted+skipped == 1
		if running+failed+interrupted+skipped == 0 {
			if done == 1 {
				status = append(status, lang.Text("Command executed"))
			} else {
				status = append(status, lang.Format("%d commands executed", done))
			}
		} else {
			for _, part := range []struct {
				key string
				n   int
			}{{"Running", running}, {"Completed", done}, {"Failed", failed}, {"Interrupted", interrupted}, {"Skipped", skipped}} {
				if part.n != 0 {
					label := lang.Text(part.key)
					if !singleControl {
						label += " " + strconv.Itoa(part.n)
						if part.key == "Completed" && running > 0 {
							label += "/" + strconv.Itoa(done+running+failed+interrupted+skipped)
						}
					}
					status = append(status, label)
				}
			}
		}
		if title != "" {
			parts = append(parts, title)
		}
		parts = append(parts, strings.Join(status, "  │  "))
	}
	var b strings.Builder
	if c.coordination() {
		b.WriteString("  ↗  ")
	} else {
		b.WriteString("  ›_  ")
	}
	parts = append(parts, c.outcomes(lang)...)
	b.WriteString(strings.Join(parts, "  ·  "))
	b.WriteString("  ›")
	return b.String()
}
