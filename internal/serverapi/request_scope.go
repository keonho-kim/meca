// Purpose: Resolve authenticated binary/file HTTP requests to their explicit project runtime.
// Pattern: Workspace lease at the transport boundary.
// Usage: Attachment, image, task and file-stream handlers borrow a scoped API.
// Related: internal/serverapi/application.go, internal/commands/server/workspaces.go.
package serverapi

import (
	"net/http"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (t *Transport) requestAPI(w http.ResponseWriter, r *http.Request, explicit string) (*API, func()) {
	reject := func(err error) (*API, func()) {
		t.writeControlReply(w, r, t.api.errorReply("", err))
		return nil, nil
	}

	id := r.Header.Get("X-Meca-Workspace")
	if len(id) > 128 || len(explicit) > 128 || len(r.Header.Values("X-Meca-Workspace")) > 1 || explicit != "" && id != "" && explicit != id {
		return reject(fault.New(diag.InvalidArgument, diag.ServerPageInvalid))
	}
	if id == "" {
		id = explicit
	}
	if id == "" {
		return t.api, func() {}
	}
	if t.api.Workspaces == nil {
		return reject(fault.New(diag.NotFound, diag.UIWorkspaceUnknown))
	}
	service, done, err := t.api.Workspaces.Acquire(r.Context(), id)
	if err != nil {
		return reject(err)
	}
	return t.api.scoped(service, id), done
}

// Reserve capacity only for the lifetime of a handler or an active stream.
func admitHTTP(w http.ResponseWriter, slots chan struct{}, busy diag.Message) bool {
	select {
	case slots <- struct{}{}:
		return true
	default:
		http.Error(w, diag.Text(busy), http.StatusTooManyRequests)
		return false
	}
}
