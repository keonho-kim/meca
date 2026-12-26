// Purpose: Own task worker lifecycle and exchange runtime results and terminal outcomes.
// Pattern: Cancellable worker lifecycle.
// Usage: Started by local chat submission or chat input; joined by Run.
// Related: internal/agent/session/request.go, internal/agent/run/run.go, internal/tui/session/events.go.
package session

import (
	"context"
	"crypto/rand"
	"time"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/diagnostics"
	"github.com/keonho-kim/meca/internal/policy"
)

func (a *app) startRequest(input requestinput.Request) {
	if a.work.state.active() {
		return
	}
	mode := a.team.mode
	if input.CompactOnly {
		mode = work.Single
	}
	if mode != work.Single && a.opts.Team == nil {
		a.status = a.language.Text("Team execution is unavailable")
		return
	}
	if mode == work.Team {
		a.team.begin()
	}
	a.chat.output.Follow = true
	a.chat.setStream("", "")
	a.chat.meter = usage.New(time.Now())
	a.chat.measurements = runrecord.Statistics{}
	a.chat.refreshAfter = time.Time{}
	a.chat.runSummary = nil
	a.chat.retry = retryNotice{}
	a.stopNotice = ""
	a.work.state = workerAgent
	a.clearToolActivity()
	a.startElapsed()
	a.status = ""
	a.sentAt = time.Now()
	a.inputPaint, a.outputPaint = true, false
	a.requestClock = diagnostics.WithFields(a.ctx, "request_id", rand.Text())
	ctx, cancel := context.WithCancel(a.requestClock)
	a.work.cancel = cancel
	var steering chan requestinput.Request
	if !input.CompactOnly {
		steering = make(chan requestinput.Request, 16)
	}
	a.compose.steering = steering
	var steeringReady chan struct{}
	if mode != work.Single {
		steeringReady = make(chan struct{}, 1)
	}
	a.compose.steeringReady = steeringReady
	reader, settings := a.opts.Files, policy.System
	exists := func(ctx context.Context, path string) bool {
		_, err := reader.Reference(ctx, settings, path)
		return err == nil
	}
	options := agentrequest.Options{Meter: a.chat.meter, Runtime: agentrequest.Runtime{Config: a.opts.Config, Selection: a.connection.selection, Session: a.opts.Session,
		Tools: a.opts.Tools, Skills: a.opts.Skills, Store: a.opts.Store, Vault: a.opts.Vault,
		LoadPrompts: a.opts.LoadPrompts}, SteeringReady: steeringReady,
		PollSteering: func() []string {
			var out []string
			for {
				select {
				case request := <-steering:
					out = append(out, request.Resolve(ctx, exists))
				default:
					return out
				}
			}
		}, Generator: a.connection.client,
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer cancel()
		options.BindInput(ctx, input, exists)
		delivery := requestDelivery{team: mode == work.Team}
		emit := func(event runrecord.Event) error {
			return delivery.emit(ctx, a.ctx, a.events, event)
		}
		if mode == work.Swarm {
			options.AssignmentsChanged = func(update work.AssignmentUpdate) { _ = a.post(ctx, notice{SwarmChanged: &update}) }
		}
		result, err := teamrequest.Execute(ctx, a.opts.Team, mode, options, emit)
		delivery.post(a.ctx, a.events, notice{Done: true, CompactOnly: input.CompactOnly, Err: err, RunStatus: result.Status})
	}()
}
