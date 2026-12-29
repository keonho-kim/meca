//go:build desktop

// Purpose: Send opt-in task outcomes without leaking project names or response text.
// Pattern: Lazy native notification service with one coalescing mailbox.
// Usage: Shell receives only committed terminal outcomes from the server.
// Related: cmd/meca/desktop.go, internal/desktop/shell/app.go.
package shell

import (
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type alerts struct {
	mu      sync.Mutex
	service *notifications.NotificationService
	enabled atomic.Bool
	failed  atomic.Bool
	wake    chan struct{}
	done    chan struct{}
}

func (s *Shell) notifications(enable bool, interactive bool) {
	a := &s.alerts
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.quitting.Load() {
		return
	}
	if enable && a.service == nil {
		service := notifications.New()
		if service.ServiceStartup(s.app.Context(), application.ServiceOptions{}) == nil {
			a.service = service
			service.OnNotificationResponse(func(notifications.NotificationResult) { s.show() })
			a.wake = make(chan struct{}, 1)
			a.done = make(chan struct{})
			go func() {
				defer close(a.done)
				for range a.wake {
					failed := a.failed.Swap(false)
					if !a.enabled.Load() {
						continue
					}
					body := "Task completed."
					if failed {
						body = "A task needs attention."
					}
					_ = service.SendNotification(notifications.NotificationOptions{ID: "meca-task", Title: "MECA", Body: body})
				}
			}()
		}
	}
	if enable {
		allowed := false
		if a.service != nil {
			if interactive {
				allowed, _ = a.service.RequestNotificationAuthorization()
			} else {
				allowed, _ = a.service.CheckNotificationAuthorization()
			}
		}
		if !allowed {
			if interactive {
				s.app.Dialog.Warning().SetMessage("Notifications are unavailable. Check system settings and application permissions.").Show()
			}
			return
		}
	}
	a.enabled.Store(enable)
	if interactive {
		s.prefs.mu.Lock()
		s.prefs.Notifications = enable
		_ = s.prefs.save()
		s.prefs.mu.Unlock()
	}
}

func (a *alerts) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.service != nil {
		a.enabled.Store(false)
		close(a.wake)
		<-a.done
		_ = a.service.ServiceShutdown()
	}
}

// Finished runs outside the server lock. Shutdown joins all producers before closing the mailbox.
func (s *Shell) Finished(success bool) {
	if !s.alerts.enabled.Load() || s.quitting.Load() {
		return
	}
	if !success {
		s.alerts.failed.Store(true)
	}
	select {
	case s.alerts.wake <- struct{}{}:
	default:
	}
}
