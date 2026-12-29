// Purpose: Serve the same cancellable file-change stream over native HTTP and Protobuf RPC.
// Pattern: Streaming transport adapter.
// Usage: The browser opens GET /v1/files/events; RPC clients use WatchFiles.
// Related: internal/commands/server/editor.go, internal/serverapi/rpc.go.
package serverapi

import (
	"context"
	"net/http"
	"net/url"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protojson"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/serverapi/admission"
	"github.com/keonho-kim/meca/internal/serverapi/eventstream"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"github.com/keonho-kim/meca/internal/serverapi/gen/mecav1/mecav1connect"
)

func (a *API) WatchFiles(ctx context.Context, r *v1.FileWatchRequest, stream mecav1connect.MecaServiceWatchFilesServerStream) error {
	if len(r.GetPath()) > 4096 || len(r.GetWorkspaceId()) > 128 {
		return connect.NewError(connect.CodeInvalidArgument, diag.Text(diag.ServerPageInvalid))
	}
	admission.ReleaseInput(ctx)
	api := a
	if a.Workspaces != nil && r.GetWorkspaceId() != "" {
		s, done, err := a.Workspaces.Acquire(ctx, r.GetWorkspaceId())
		if err != nil {
			return a.rpcError(err)
		}
		defer done()
		api = a.scoped(s, r.GetWorkspaceId())
	}
	return api.rpcError(api.Service.WatchFiles(ctx, r.GetPath(), func(change fileview.FileChange) error {
		return stream.Send(&v1.FileChange{Path: r.GetPath(), Refresh: change.Refresh, ChangedNames: change.Names, Rescan: change.Rescan})
	}))
}

func (t *Transport) filesWatch(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	for key, values := range query {
		if (key != "path" && key != "workspace_id") || len(values) != 1 {
			err = fault.New(diag.InvalidArgument, diag.ServerPageInvalid)
		}
	}
	if err != nil || len(query.Get("path")) > 4096 || len(query.Get("workspace_id")) > 128 {
		t.writeControlReply(w, r, t.api.errorReply("", fault.New(diag.InvalidArgument, diag.ServerPageInvalid)))
		return
	}
	if id := query.Get("workspace_id"); id != "" {
		r.Header.Set("X-Meca-Workspace", id)
	}
	api, release := t.requestAPI(w, r)
	if api == nil {
		return
	}
	defer release()
	if !admitHTTP(w, t.streams, diag.ServerapiTooManyObservers) {
		return
	}
	defer func() { <-t.streams }()
	writer, err := eventstream.New(w)
	if err != nil {
		return
	}
	err = api.Service.WatchFiles(r.Context(), query.Get("path"), func(change fileview.FileChange) error {
		body, err := protojson.Marshal(&v1.FileChange{Path: query.Get("path"), Refresh: change.Refresh, ChangedNames: change.Names, Rescan: change.Rescan})
		if err != nil {
			return err
		}
		if err := writer.Send("change", "", body); err != nil {
			return err
		}
		return writer.Flush()
	})
	if err != nil && r.Context().Err() == nil {
		body, _ := protojson.Marshal(&v1.FileChange{Error: fault.PublicMessage(err, api.Redact), ErrorCode: string(fault.Code(err))})
		_ = writer.Send("change", "", body)
		_ = writer.Flush()
	}
}
