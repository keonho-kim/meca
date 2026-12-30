// Purpose: Observe user steering and command completions during provider preparation and generation.
// Pattern: Joined I/O worker with synchronous event handoff.
// Usage: Cancel only the superseded model I/O and join it before the next decision.
// Related: internal/agent/run/commands.go, internal/agent/run/decision_request.go, internal/agent/run/usage.go.
package run

import (
	"context"
	"errors"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *execution) observeModelIO(ctx context.Context, input *decisionInput, send modelapi.Stream, consume func(modelapi.Event) error) error {
	commands, ok := s.runner.Tools.(toolapi.CommandExecutor)
	active := ok && commands.HasCommands()
	ready := input.ready
	if !active && ready == nil {
		return send(ctx, consume)
	}
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	var events chan modelapi.Event
	var reply chan error
	var emit func(modelapi.Event) error
	if consume != nil {
		// A single acknowledgement preserves serial backpressure and error ordering.
		events, reply = make(chan modelapi.Event), make(chan error, 1)
		emit = func(event modelapi.Event) error {
			select {
			case events <- event:
			case <-child.Done():
				return child.Err()
			}
			select {
			case err := <-reply:
				return err
			case <-child.Done():
				return child.Err()
			}
		}
	}
	done := make(chan error, 1)
	go func() { done <- faults.Guard(func() error { return send(child, emit) }) }()
	var updates <-chan struct{}
	if active {
		updates = commands.CommandUpdates()
	}
	observe := func() error {
		_, err := s.collectCommands(ctx)
		return err
	}
	var failure error
	for {
		select {
		case _, open := <-ready:
			if !open {
				ready = nil
			}
			if failure != nil || ctx.Err() != nil {
				continue
			}
			if poll := s.runner.PollSteering; poll != nil {
				// A boundary poll may have already drained this notification.
				input.messages = poll()
				if len(input.messages) == 0 {
					continue
				}
			}
			// Team signals close only after the room has committed the input.
			// Leave the conversation and running effects on their original context.
			input.interrupted = true
			cancel()
			err := <-done
			if faults.IsPanic(err) {
				return err
			}
			return ctx.Err()
		case message := <-events:
			if message.Done {
				// A complete reply goes through normal publication/effect checks.
				ready = nil
			}
			if failure == nil {
				failure = consume(message)
			}
			reply <- failure
			if failure != nil {
				cancel()
			}
		case <-updates:
			if failure == nil {
				failure = observe()
			}
			if failure != nil {
				cancel()
			}
		case err := <-done:
			if active && failure == nil && ctx.Err() == nil {
				failure = observe()
			}
			return errors.Join(err, failure)
		case <-ctx.Done():
			cancel()
			return errors.Join(ctx.Err(), <-done, failure)
		}
	}
}
