// Purpose: Share an owned Chromium only among executors in a single collaboration.
// Pattern: Request scope with a reference-counted owner and one disposable context per peer.
// Usage: WithGroup is bound before Team or Swarm forks. Single retains its own browser.
// Related: internal/tools/browser/session.go, internal/tools/browser/start.go.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
)

type groupKey struct{}
type group struct {
	mu       sync.Mutex
	host     *Session
	endpoint string
	last     time.Time
	users    int
}
type membership struct {
	owner *group
	link  *websocket.Conn
}

func WithGroup(ctx context.Context) context.Context {
	return context.WithValue(ctx, groupKey{}, &group{})
}

// No caller can supply a debugging address. The endpoint must come directly
// from the pinned helper that launched our own otherwise empty browser.
func (g *group) start(ctx context.Context, paths runtime.Paths) error {
	host := &Session{redact: func(s string) string { return s }, paths: runtime.Paths{Agent: paths.Agent, Browser: paths.Browser}}
	if err := host.initFiles(); err != nil {
		return err
	}
	g.host = host
	page, err := host.invoke(ctx, "open", "about:blank")
	page.Close()
	if err != nil {
		return err
	}
	address, err := host.debugAddress(ctx)
	if err != nil {
		return err
	}
	g.last = time.Now()
	g.endpoint = address
	return nil
}

func (g *group) borrow(ctx context.Context, paths runtime.Paths) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.host == nil {
		if err := g.start(ctx, paths); err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			defer cancel()
			return "", errors.Join(err, g.stop(cleanup))
		}
	}
	g.users++
	return g.endpoint, nil
}

func (g *group) stop(ctx context.Context) error {
	if g.host == nil {
		return nil
	}
	host := g.host
	g.host = nil
	g.endpoint = ""
	return host.closeLocked(ctx)
}

func (m *membership) leave(ctx context.Context) error {
	if m == nil {
		return nil
	}
	// Chromium disposes the context when this exact CDP connection detaches.
	if m.link != nil {
		_ = m.link.CloseNow()
	}
	g := m.owner
	g.mu.Lock()
	defer g.mu.Unlock()
	g.users--
	if g.users == 0 {
		return g.stop(ctx)
	}
	return nil
}

func (s *Session) join(ctx context.Context) error {
	g, _ := ctx.Value(groupKey{}).(*group)
	if g == nil || os.Getenv("MECA_BROWSER_ISOLATION") == "process" {
		return nil
	}
	address, err := g.borrow(ctx, s.paths)
	if err != nil {
		return err
	}
	member := &membership{owner: g}
	s.member = member
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{DisableKeepAlives: true}}
	link, _, err := websocket.Dial(ctx, address, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return fault.Errorf(diag.BrowserContext)
	}
	member.link = link
	var contextID, target string
	for i, method := range []string{"Target.createBrowserContext", "Target.createTarget"} {
		params := map[string]any{"disposeOnDetach": true}
		if i == 1 {
			params = map[string]any{"browserContextId": contextID, "url": "about:blank", "background": true}
		}
		if err := wsjson.Write(ctx, link, map[string]any{"id": i + 1, "method": method, "params": params}); err != nil {
			return fault.Errorf(diag.BrowserContext)
		}
		var reply struct {
			ID     int
			Result struct{ BrowserContextID, TargetID string }
		}
		if err := wsjson.Read(ctx, link, &reply); err != nil || reply.ID != i+1 {
			return fault.Errorf(diag.BrowserContext)
		}
		if i == 0 {
			contextID = reply.Result.BrowserContextID
			if contextID == "" {
				return fault.Errorf(diag.BrowserContext)
			}
		} else {
			target = reply.Result.TargetID
		}
	}
	if target == "" {
		return fault.Errorf(diag.BrowserContext)
	}
	pinned, err := s.invoke(ctx, "tab", target)
	pinned.Close()
	if err != nil {
		return fault.Errorf(diag.BrowserContext)
	}
	return nil
}

// A long-lived collaboration can outlast the helper's one-hour idle
// period. Refresh on work only. Never replace a vanished shared browser.
func (g *group) refresh(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Since(g.last) < 30*time.Minute {
		return nil
	}
	endpoint, err := g.host.debugAddress(ctx)
	if err != nil || endpoint != g.endpoint {
		return fault.Errorf(diag.BrowserContext)
	}
	g.last = time.Now()
	return nil
}

func (s *Session) debugAddress(ctx context.Context) (string, error) {
	reply, err := s.invoke(ctx, "get", "cdp-url")
	if err != nil {
		return "", err
	}
	defer reply.Close()
	var data struct {
		URL string `json:"cdpUrl"`
	}
	if json.Unmarshal(reply.data, &data) != nil {
		return "", fault.Errorf(diag.BrowserContext)
	}
	address, err := url.Parse(data.URL)
	if err != nil || address.Scheme != "ws" || !net.ParseIP(address.Hostname()).IsLoopback() || address.User != nil || address.Port() == "" || !strings.HasPrefix(address.Path, "/devtools/browser/") {
		return "", fault.Errorf(diag.BrowserContext)
	}
	return data.URL, nil
}
