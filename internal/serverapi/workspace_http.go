// Purpose: Lease the requested workspace once for binary, image and task routes.
// Pattern: Namespace routing adapter.
// Usage: Transport registers shared handlers for header and workspace-prefixed URLs.
// Related: internal/serverapi/request_scope.go, internal/serverapi/history_image.go.
package serverapi

import (
	"net/http"
	"strings"
)

func (t *Transport) resourceRoutes(mux *http.ServeMux) {
	scoped := func(next func(http.ResponseWriter, *http.Request, *API)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			api, release := t.requestAPI(w, r, r.PathValue("workspace"))
			if api == nil {
				return
			}
			defer release()
			next(w, r, api)
		}
	}
	task, history, attachment := scoped(t.taskControl), scoped(t.historyImage), scoped(t.attachment)
	mux.HandleFunc("/v1/tasks/", task)
	mux.HandleFunc("/v1/sessions/", history)
	mux.HandleFunc("/v1/attachments", attachment)
	mux.HandleFunc("/v1/attachments/", attachment)
	mux.HandleFunc("/v1/workspaces/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/v1/workspaces/"), "/", 2)
		if len(parts) != 2 || parts[0] == "" || len(parts[0]) > 128 {
			http.NotFound(w, r)
			return
		}
		r = r.Clone(r.Context())
		r.SetPathValue("workspace", parts[0])
		r.URL.Path = "/v1/" + parts[1]
		r.URL.RawPath = ""
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/sessions/"):
			history(w, r)
		case strings.HasPrefix(r.URL.Path, "/v1/tasks/"):
			task(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}
