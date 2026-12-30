//go:build desktop

// Purpose: Persist normal window geometry and appearance independently of the random port.
// Pattern: Atomic preferences file.
// Usage: Native window events and authenticated WebUI appearance changes save durable state.
// Related: internal/config/statefs/files.go, internal/desktop/shell/windows.go.
package shell

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

type preferences struct {
	mu                sync.Mutex
	state             string
	Bounds            application.Rect
	Appearance        string
	Notifications     bool
	ExtensionsOffered bool `json:"ExtensionsOffered,omitempty"`
}

func (p *preferences) load() bool {
	f, err := os.Open(filepath.Join(p.state, "desktop.json"))
	if err == nil {
		defer f.Close()
		_ = json.NewDecoder(io.LimitReader(f, 4096)).Decode(p)
	}
	switch p.Appearance {
	case "light", "dark", "system":
	default:
		p.Appearance = "system"
	}
	return p.Notifications
}

func (p *preferences) setNotifications(enabled bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Notifications = enabled
	_ = p.save()
}

func (p *preferences) save() error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return statefs.Write(p.state, "desktop.json", data)
}

func (p *preferences) theme() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Appearance
}

func (p *preferences) setTheme(value string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	previous := p.Appearance
	p.Appearance = value
	if err := p.save(); err != nil {
		p.Appearance = previous
		return err
	}
	return nil
}

func (p *preferences) saveBounds(b application.Rect) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b.Width > 0 && b.Height > 0 && b != p.Bounds {
		p.Bounds = b
		_ = p.save()
	}
}

func (p *preferences) restore(o *application.WebviewWindowOptions) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.Bounds
	if b.Width >= o.MinWidth && b.Height >= o.MinHeight && b.Width <= 32768 && b.Height <= 32768 {
		o.InitialPosition = application.WindowXY
		o.Width, o.Height, o.X, o.Y = b.Width, b.Height, b.X, b.Y
	}
}

func visible(b application.Rect, screens []*application.Screen) bool {
	for _, screen := range screens {
		r := screen.Bounds
		if b.Y >= r.Y && b.Y < r.Y+r.Height-32 && b.X+b.Width > r.X+64 && b.X < r.X+r.Width-64 {
			return true
		}
	}
	return false
}

// ClaimExtensionOffer lets the first native window own onboarding, including
// when the user defers all downloads. Other windows use the settings tab.
func (s *Shell) ClaimExtensionOffer() (bool, error) {
	p := &s.prefs
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ExtensionsOffered {
		return false, nil
	}
	p.ExtensionsOffered = true
	if err := p.save(); err != nil {
		p.ExtensionsOffered = false
		return false, err
	}
	return true, nil
}
