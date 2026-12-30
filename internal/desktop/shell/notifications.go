//go:build desktop

// Purpose: Send opt-in task outcomes without leaking project names or response text.
// Pattern: Lazy native notification service with one coalescing mailbox.
// Usage: Shell receives only committed terminal outcomes from the server.
// Related: cmd/meca/desktop.go, internal/desktop/shell/app.go.
package shell

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type alerts struct {
	mu                 sync.Mutex
	service            *notifications.NotificationService
	enabled, failed    bool
	authorizing, muted bool
	closed             bool
	wake               chan struct{}
	done               chan struct{}
}

func (s *Shell) notifications(enable, interactive bool) {
	a := &s.alerts
	a.mu.Lock()
	if s.quitting.Load() {
		a.mu.Unlock()
		return
	}
	if !enable {
		a.enabled, a.failed, a.muted = false, false, true
		s.prefs.setNotifications(false)
		a.mu.Unlock()
		return
	}
	a.muted = false
	if a.authorizing {
		a.mu.Unlock()
		return
	}
	if a.service == nil {
		service := notifications.New()
		if service.ServiceStartup(s.app.Context(), application.ServiceOptions{}) == nil {
			service.OnNotificationResponse(func(notifications.NotificationResult) { s.show() })
			a.service = service
		}
	}
	service := a.service
	a.authorizing = true
	a.mu.Unlock()
	// The OS may wait for a user decision. Neither completion nor quit waits for it.
	allowed := false
	if service != nil {
		if interactive {
			allowed, _ = service.RequestNotificationAuthorization()
		} else {
			allowed, _ = service.CheckNotificationAuthorization()
		}
	}

	a.mu.Lock()
	a.authorizing = false
	if a.closed {
		a.mu.Unlock()
		if service != nil {
			_ = service.ServiceShutdown()
		}
		return
	}
	if s.quitting.Load() || a.muted {
		a.mu.Unlock()
		return
	}
	a.enabled = allowed
	if allowed {
		if a.wake == nil {
			a.wake = make(chan struct{}, 1)
			a.done = make(chan struct{})
			go s.deliverNotifications(service)
		}
		if interactive {
			s.prefs.setNotifications(true)
		}
	}
	a.mu.Unlock()
	if !allowed && interactive {
		s.app.Dialog.Warning().SetMessage(s.text("notificationsUnavailable")).Show()
	}
}

func (s *Shell) deliverNotifications(service *notifications.NotificationService) {
	a := &s.alerts
	defer close(a.done)
	for range a.wake {
		a.mu.Lock()
		enabled, failed := a.enabled, a.failed
		a.failed = false
		a.mu.Unlock()
		if !enabled {
			continue
		}
		body := "Task completed."
		if failed {
			body = "A task needs attention."
		}
		_ = service.SendNotification(notifications.NotificationOptions{ID: "meca-task", Title: "MECA", Body: s.text(body)})
	}
}

func (a *alerts) close() {
	a.mu.Lock()
	a.enabled = false
	if a.wake != nil {
		close(a.wake)
	}
	done := a.done
	a.mu.Unlock()
	if done != nil {
		<-done
	}
	// A pending OS prompt retains its own borrow until it returns.
	a.mu.Lock()
	a.closed = true
	service, pending := a.service, a.authorizing
	a.service = nil
	a.mu.Unlock()
	if service != nil && !pending {
		_ = service.ServiceShutdown()
	}
}

// Finished coalesces simultaneous task completions without losing a failure.
func (s *Shell) Finished(success bool) {
	a := &s.alerts
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.enabled || s.quitting.Load() {
		return
	}
	a.failed = a.failed || !success
	select {
	case a.wake <- struct{}{}:
	default:
	}
}
