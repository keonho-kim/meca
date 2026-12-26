// Purpose: Show active child work even when a teammate waits or finishes.
// Pattern: Per-assignment latest peer activity and sampled stream progress.
// Usage: Child event delivery is serialized by the room; model-slot waits can arrive concurrently.
// Related: internal/commands/teamrequest/dashboard.go, internal/agent/run/usage.go.
package teamrequest

import (
	"fmt"
	"github.com/keonho-kim/meca/internal/agent/board"
	"strings"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
)

type childActivity struct {
	author string
	owner  *coordinator
	slot   int
	mu     sync.Mutex
	peers  map[string]activityLabel
}
type activityLabel struct{ phase, tool string }

func (a *childActivity) waiting() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.peers) == 0 {
		a.owner.phase(a.slot, "waiting", "", "")
	}
}

func (a *childActivity) update(agent, phase, tool string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if agent != "" {
		if a.peers == nil {
			a.peers = make(map[string]activityLabel)
		}
		if phase == "" {
			delete(a.peers, agent)
		} else {
			a.peers[agent] = activityLabel{phase, tool}
		}
		if phase == "" || tool == "wait" || tool == "wait_command" {
			for _, p := range a.peers {
				phase, tool = p.phase, p.tool
				if tool != "wait" && tool != "wait_command" {
					break
				}
			}
			if phase == "" {
				phase = "running"
			}
		}
	}
	a.owner.phase(a.slot, phase, tool, "")
}

func (a *childActivity) observe(e record.Event) {
	c := a.owner
	switch e.Kind {
	case "usage_progress", "usage", "generation_finished":
		if notify := c.base.ChildUsageChanged; notify != nil {
			notify(e.Kind != "usage_progress")
		}
	case "model_activity":
		if e.Activity == nil || e.Activity.Finished {
			return
		}
		if n := e.Activity.ReceivedBytes; n > 0 {
			value := fmt.Sprintf("%d B", n)
			if n >= 1024 {
				value = fmt.Sprintf("%.1f KiB", float64(n)/1024)
			}
			a.update(e.Agent, "receiving", value)
		} else if e.Activity.FirstOutput.IsZero() {
			a.update(e.Agent, "model", "")
			if notify := c.base.ChildUsageChanged; notify != nil {
				notify(true)
			}
		}
	case "tool_waiting":
		a.update(e.Agent, "workspace", "")
	case "compaction_started":
		a.update(e.Agent, "compacting", "")
	case "tool_started":
		if e.Call != nil {
			name := c.base.Vault.Redact(e.Call.Name)
			agent := e.Agent
			if agent == "" {
				agent = a.author
			}
			// Only project the prepared workspace target; never the command body.
			switch name {
			case "read_file", "write_file", "edit_file", "append_file", "patch_file", "create_directory", "list_directory":
				_, target, _ := strings.Cut(e.Text, " ")
				if target != "" {
					c.progress(a.slot, agent, board.Title(c.base.Vault.Redact(target)), "")
				}
			}
			a.update(e.Agent, "tool", name)
		}
	case "progress", "team_progress", "team_message":
		if e.Kind == "team_message" {
			a.update(e.Agent, "", "")
		}
		text := c.base.Vault.Redact(e.Text)
		if e.Agent == "" {
			e.Agent = a.author
		}
		if text != "" {
			c.progress(a.slot, c.base.Vault.Redact(e.Agent), text, "")
		}
	}
}

// A quiet model is not a failed model. Only a new event resumes its live label.
func (c *coordinator) checkSilence(now time.Time) {
	c.publishing.Lock()
	defer c.publishing.Unlock()
	for i, last := range c.receiving {
		if !last.IsZero() && now.Sub(last) >= 30*time.Second {
			c.publishPhase(i, "quiet", "", "", "", "", nil)
		}
	}
}
