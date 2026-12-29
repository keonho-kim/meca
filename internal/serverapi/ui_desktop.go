//go:build !server

// Purpose: Expose appearance persistence and external links only to native windows.
// Pattern: Authenticated presentation adapter.
// Usage: Requests carry an app session, matching origin and UI header.
// Related: internal/serverapi/desktop.go, internal/serverapi/ui_auth.go.
package serverapi

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (t *Transport) desktopAction(w http.ResponseWriter, r *http.Request) {
	session := t.browserSession(r)
	if session == nil || !session.native {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var action struct {
		Theme     string
		Link      string
		Workspace string
		Path      string
	}
	body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if readErr != nil || decodeExactJSON(body, &action) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var err error
	switch {
	case action.Path != "" && action.Workspace != "" && action.Link == "" && action.Theme == "":
		if t.api.Workspaces == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		file, ok := t.api.Workspaces.WorkspaceFile(action.Workspace, action.Path)
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		err = t.api.Desktop.Reveal(file)
	case action.Path != "" || action.Workspace != "":
		w.WriteHeader(http.StatusBadRequest)
		return
	case action.Link == "" && (action.Theme == "dark" || action.Theme == "light" || action.Theme == "system"):
		err = t.api.Desktop.SetTheme(action.Theme)
	case action.Link != "" && action.Theme == "":
		u, parseErr := url.Parse(action.Link)
		if parseErr != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.ContainsAny(action.Link, "\\\r\n") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		err = t.api.Desktop.OpenLink(u.String())
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Desktop) claim(ticket string) (bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	value, ok := d.tickets[ticket]
	delete(d.tickets, ticket)
	return value.native, ok && value.until.After(time.Now())
}
