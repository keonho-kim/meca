// Purpose: Adopt completed worker results and restore the terminal interaction state.
// Pattern: Worker result state transition.
// Usage: The event loop invokes finishWorker when a task or connection completes.
// Related: internal/tui/session/events.go, internal/tui/session/connection.go.
package session

import (
	"context"
	"errors"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/tui/transcript"
)

func (a *app) finishWorker(n notice) {
	a.restoreSteering()
	active, cancelled := a.work.state.agent(), a.work.state.stopping()
	defer func() {
		if active {
			a.finishPending(n.Err == nil && !cancelled && n.RunStatus == runrecord.Answered)
		}
	}()
	a.team.finish(&a.chat.output)
	if active && a.team.mode == work.Swarm {
		a.team.hud.Sync(a.opts.Team.Assignments())
	}
	a.chat.finishUsage()
	stopped := a.work.state.stopping()
	a.work.state = workerIdle
	a.resetIndicators()
	a.stopElapsed()
	a.clearToolActivity()
	a.work.cancel = nil
	if n.Err != nil {
		a.chat.complete(a.chat.thinking, a.chat.stream, transcript.Formatter{Language: a.language})
	}
	if active && a.chat.runSummary != nil {
		a.chat.output.AppendBlock(*a.chat.runSummary)
	}
	a.chat.runSummary = nil
	a.chat.retry = retryNotice{}
	a.chat.setStream("", "")
	a.status = ""
	if n.Err != nil && !(stopped && errors.Is(n.Err, context.Canceled)) {
		a.status = a.opts.Vault.Redact(n.Err.Error())
	}
	if n.CompactOnly {
		if n.Err == nil {
			a.status = a.language.Text(diag.Text(diag.ManualCompactionDone))
		} else {
			a.status = a.language.Text(a.status)
		}
	}
	if stopped && errors.Is(n.Err, context.Canceled) && a.page == "chat" {
		a.stopNotice = a.language.Text("Stopped. Send a message to continue")
		if n.SetupRevision > 0 {
			a.stopNotice = a.language.Text("Connection cancelled")
		}
	}
	if n.Commit != nil {
		adopted, err := a.adoptConnection(n)
		if adopted {
			a.stopNotice = ""
		}
		if n.ModelForm {
			if adopted {
				a.closeModelForm()
				a.page = "chat"
			} else if f := a.connection.modelForm; f != nil {
				f.Saving = false
				a.page = "model"
			}
		}
		if err != nil && !(stopped && !adopted && errors.Is(err, context.Canceled)) {
			a.status = a.opts.Vault.Redact(err.Error())
		}
		return
	}
	if n.ModelForm {
		a.finishModelFormSetup(n)
		return
	}
	if _, err := a.adoptConnection(n); err != nil {
		n.Err = err
		a.status = a.opts.Vault.Redact(err.Error())
	}
	if n.Diagnostic && n.Err == nil {
		a.status = a.language.Text("Model connection diagnostics passed")
	}
	if n.Diagnostic && a.connection.modelForm != nil && a.connection.modelForm.Saving {
		if n.Err != nil {
			a.connection.modelForm.Saving, a.page = false, "model"
		} else {
			a.saveModelForm()
		}
	}
}
