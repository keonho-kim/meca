// Purpose: Verify reasoning preferences survive restart, remain responsive and report persistence failures.
// Pattern: Isolated configuration and controlled background-save tests.
// Usage: go test ./internal/tui/session -run TestThinkingPreference.
// Related: internal/tui/session/thinking_folding.go, internal/config/update.go.
package session

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gdamore/tcell/v3"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func TestThinkingPreferenceRestoresBothChoices(t *testing.T) {
	a := fixture(t)
	if err := a.opts.Store.RecordEvent(a.ctx, a.opts.Session.ID, runrecord.Event{Kind: "thinking", Thinking: thinkingMarkdown}); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{true, false} {
		a.press(tcell.KeyCtrlG)
		a.receiveThinkingSave(<-a.thinkingSave.done)
		saved, err := config.Load(a.opts.State)
		if err != nil || saved.UI.AutoCollapseThinking != enabled {
			t.Fatal("thinking-fold preference was not persisted", saved.UI, err)
		}
		opts := a.opts
		opts.Config = saved
		restored := terminalFixture(t, opts)
		if err := restored.loadHistory(); err != nil {
			t.Fatal(err)
		}
		block := restored.chat.output.Blocks[0]
		if block.Details != thinkingMarkdown || (block.Text == block.Summary) != enabled {
			t.Fatal("restored presentation lost the preference or original reasoning")
		}
	}
}

func TestThinkingPreferenceCoalescesAndFinishesOnExit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := screenFixture(t)
		a.work.state = workerAgent
		entered, release := make(chan struct{}), make(chan struct{})
		finish := sync.OnceFunc(func() { close(release) })
		defer finish()
		current := config.Defaults()
		var writes []bool
		a.opts.UpdateConfig = func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
			if len(writes) == 0 {
				close(entered)
				select {
				case <-release:
				case <-ctx.Done():
					return current, ctx.Err()
				}
			}
			apply(&current)
			writes = append(writes, current.UI.AutoCollapseThinking)
			return current, nil
		}
		a.press(tcell.KeyCtrlG)
		<-entered
		for range 3 {
			a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModRCtrl))
		}
		a.runes("draft")
		if a.compose.editor.String() != "draft" || a.work.state != workerAgent || a.chat.output.AutoCollapseThinking {
			t.Fatal("saving blocked input, changed task ownership or lost the latest choice")
		}
		finished := make(chan struct{})
		go func() { a.shutdown(); close(finished) }()
		synctest.Wait()
		select {
		case <-finished:
			t.Fatal("shutdown returned before saving the queued choice")
		default:
		}
		finish()
		<-finished
		if !slices.Equal(writes, []bool{true, false}) {
			t.Fatal("latest choice was lost or redundant intermediate choices were persisted", writes)
		}
	})
}

func TestThinkingPreferenceFailureKeepsViewAndReportsError(t *testing.T) {
	a := screenFixture(t)
	failure := errors.New("configuration is read-only")
	a.opts.UpdateConfig = func(context.Context, func(*config.Config)) (config.Config, error) {
		return config.Config{}, failure
	}
	a.press(tcell.KeyCtrlG)
	a.receiveThinkingSave(<-a.thinkingSave.done)
	if !a.chat.output.AutoCollapseThinking || !strings.Contains(a.stopNotice, "추론 접기 설정 저장 실패") || !strings.Contains(a.stopNotice, failure.Error()) {
		t.Fatal("save failure hid its effect or discarded the current view preference")
	}
	a.runes("draft")
	if keymapLabels(t, a)["Ctrl+G"] != "추론 접기: 켜짐 · 미저장" {
		t.Fatal("editing cleared the unsaved preference status")
	}
	a.opts.UpdateConfig = func(_ context.Context, apply func(*config.Config)) (config.Config, error) {
		next := config.Defaults()
		apply(&next)
		return next, nil
	}
	a.press(tcell.KeyCtrlG)
	a.receiveThinkingSave(<-a.thinkingSave.done)
	if keymapLabels(t, a)["Ctrl+G"] != "추론 접기: 꺼짐" || a.stopNotice != "추론 접기: 꺼짐" {
		t.Fatal("successful persistence did not settle the preference status")
	}
}

func TestThinkingPreferenceFailurePreservesSessionResult(t *testing.T) {
	terminalFailure := tcell.NewEventError(errors.New("terminal read failed"))
	for _, scenario := range []struct {
		name, command string
		event         tcell.Event
		action        Action
		err           error
	}{
		{"exit", "", tcell.NewEventKey(tcell.KeyCtrlC, "", 0), Exit, nil},
		{"new conversation", "!new", tcell.NewEventKey(tcell.KeyEnter, "", 0), NewSession, nil},
		{"terminal failure", "", terminalFailure, Exit, terminalFailure},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			a := fixture(t)
			a.opts.UpdateConfig = func(context.Context, func(*config.Config)) (config.Config, error) {
				return config.Config{}, errors.New("configuration is read-only")
			}
			var output bytes.Buffer
			sink, err := diagnostics.New(diagnostics.Options{Writer: &output, Redact: a.opts.Vault.Redact})
			if err != nil {
				t.Fatal(err)
			}
			defer sink.Close()
			ctx, cancel := context.WithTimeout(diagnostics.WithSink(t.Context(), sink), 5*time.Second)
			defer cancel()
			type result struct {
				action Action
				err    error
			}
			finished := make(chan result, 1)
			go func() { action, err := Run(ctx, a.screen, a.opts); finished <- result{action, err} }()
			a.screen.EventQ() <- tcell.NewEventKey(tcell.KeyCtrlG, "", 0)
			for _, key := range scenario.command {
				a.screen.EventQ() <- tcell.NewEventKey(tcell.KeyRune, string(key), 0)
			}
			a.screen.EventQ() <- scenario.event
			select {
			case got := <-finished:
				if got.action != scenario.action || !errors.Is(got.err, scenario.err) {
					t.Fatal("preference persistence replaced the requested session action", got.action, got.err)
				}
			case <-ctx.Done():
				t.Fatal("session action did not finish its preference save")
			}
			if err := sink.Close(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), string(diagcatalog.UIOperationFailed)) {
				t.Fatal("shutdown lost the preference failure diagnostic")
			}
		})
	}
}
