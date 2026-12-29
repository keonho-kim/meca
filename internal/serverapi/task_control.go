// Purpose: Expose authenticated task status and cancellation on every protocol.
// Pattern: HTTP control adapter over existing application commands.
// Usage: Native clients use /v1/tasks/{id} controls independently of observer streams.
// Related: internal/serverapi/commands.go, internal/commands/server/controls.go.
package serverapi

import (
	"net/http"
	"strings"

	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

func (t *Transport) taskControl(w http.ResponseWriter, r *http.Request) {
	api, release := t.requestAPI(w, r)
	if api == nil {
		return
	}
	defer release()
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v1/tasks/"), "/")
	if len(parts) == 0 || parts[0] == "" || len(parts[0]) > 128 {
		http.NotFound(w, r)
		return
	}
	cmd := &v1.Command{}
	switch {
	case r.Method == "GET" && len(parts) == 1:
		cmd.Operation = &v1.Command_TaskStatus{TaskStatus: &v1.TaskRequest{TaskId: parts[0]}}
	case r.Method == "POST" && len(parts) == 2 && parts[1] == "cancel":
		cmd.Operation = &v1.Command_Cancel{Cancel: &v1.TaskRequest{TaskId: parts[0]}}
	default:
		http.NotFound(w, r)
		return
	}
	reply, _ := api.Call(r.Context(), cmd)
	t.writeControlReply(w, r, reply)
}
