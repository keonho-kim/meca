// Purpose: Dispatch typed external commands to the server use cases without owning execution state.
// Pattern: Transport boundary adapter.
// Usage: HTTP, WebSocket and Protobuf RPC use the same API.Call implementation.
// Related: api/meca/v1/control.proto, internal/commands/server/service.go.
package serverapi

import (
	"context"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/commands/extensions"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/serverapi/admission"
	"github.com/keonho-kim/meca/internal/serverapi/detail"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	"google.golang.org/protobuf/proto"
)

// Desktop is supplied only by the native host. HTTP credential policy and
// workspace validation stay with the transport.
type Desktop interface {
	Theme() string
	SetTheme(string) error
	OpenLink(string) error
	Reveal(string) error
}

// Monitor is available only in the native app that owns these views.
type Monitor interface {
	Registry() *surface.Registry
	Open()
	Enabled() (bool, error)
	Set(context.Context, bool) error
}

type API struct {
	Monitor          Monitor
	Views            *surface.Registry
	ClaimLaunch      func(origin, key string) (native, ok bool)
	Desktop          Desktop
	Extensions       *extensions.Manager
	UsageReport      func(context.Context, string, string) (model.UsageReport, error)
	Host             *host.Registry
	PickFolder       func(context.Context) (string, error)
	ScopeID          string
	Workspaces       *server.Workspaces
	Remember         func(string) error
	Service          *server.Service
	Redact           func(string) string
	NewMask          func() func(string, bool) string
	RedactPreview    func(string) string
	RedactRange      func(string, int, int) (string, error)
	RedactionVersion func() int
	Details          *detail.Cache
	readOnce         sync.Once
	reads            *admission.Budget
	browseOnce       sync.Once
	browse           *admission.Budget
	events           eventProjectionCache
}

func (a *API) Call(ctx context.Context, cmd *v1.Command) (result *v1.Reply, cause error) {
	if cmd.GetWorkspaceId() != "" && (len(cmd.GetWorkspaceId()) > 128 || a.Workspaces == nil && a.ScopeID != cmd.GetWorkspaceId()) {
		return a.errorReply(cmd.GetId(), faults.New(diagcatalog.NotFound, diagcatalog.UIWorkspaceUnknown)), nil
	}
	if a.Workspaces != nil && cmd.GetWorkspaceId() != "" && a.ScopeID != cmd.GetWorkspaceId() {
		service, done, err := a.Workspaces.Acquire(ctx, cmd.GetWorkspaceId())
		if err != nil {
			return a.errorReply(cmd.GetId(), err), nil
		}
		defer done()
		return a.scoped(service, cmd.GetWorkspaceId()).Call(ctx, cmd)
	}
	if err := admission.ResizeInput(ctx, int64(proto.Size(cmd))+4096); err != nil {
		return a.errorReply(cmd.GetId(), err), nil
	}
	started := time.Now()
	ctx = diagnostics.WithRedactor(ctx, a.Redact)
	if a.ScopeID != "" {
		ctx = diagnostics.WithFields(ctx, "workspace_id", a.ScopeID)
	}
	operation := "unknown"
	if cmd != nil {
		message := cmd.ProtoReflect()
		if field := message.WhichOneof(message.Descriptor().Oneofs().ByName("operation")); field != nil {
			operation = string(field.Name())
		}
	}
	defer func() {
		if result != nil {
			result.WorkspaceId = cmd.GetWorkspaceId()
		}
		code := result.GetError().GetCode()
		if code == "" {
			code = result.GetFileMutation().GetErrorCode()
		}
		diagnostics.Log(ctx, diagcatalog.ControlCompleted, "component", "serverapi", "operation", operation, "duration_ms", time.Since(started).Milliseconds(), "error_code", code, "task_id", result.GetTask().GetId())
	}()
	reply := &v1.Reply{Id: cmd.GetId(), Result: &v1.Reply_Ok{Ok: &v1.EmptyResult{}}}
	if len(cmd.GetId()) > 128 {
		return a.errorReply("", faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerapiCommandIDExceedsBytes)), nil
	}
	release, err := a.admitCommand(cmd)
	if err != nil {
		return a.errorReply(cmd.GetId(), err), nil
	}
	if release != nil {
		defer release()
	}
	switch op := cmd.GetOperation().(type) {
	case *v1.Command_Mcp:
		in := op.Mcp
		if in == nil {
			return a.errorReply(cmd.GetId(), faults.New(diagcatalog.InvalidArgument, diagcatalog.MCPInvalid, "request")), nil
		}
		q := mcp.Request{Action: in.Action, Server: mcp.Server{Sampling: in.Sampling, Roots: in.Roots, Name: in.Name, Scope: in.Scope, Revision: in.Revision, Transport: in.Transport, Target: in.Target, Args: in.Args, Env: in.Env, Disabled: in.Disabled}, Secret: in.Secret, ClearSecret: in.ClearSecret, Params: []byte(in.ParamsJson)}
		var data []byte
		data, err = a.Service.MCP(ctx, q)
		if err == nil {
			reply.Result = &v1.Reply_Mcp{Mcp: &v1.MCPResult{ResultJson: string(data)}}
		}
	case *v1.Command_ListSkills:
		err = a.listSkills(ctx, op.ListSkills, reply)
	case *v1.Command_GetSkill:
		err = a.getSkill(ctx, op.GetSkill, reply)
	case *v1.Command_ReadSkillFile:
		err = a.readSkillFile(ctx, op.ReadSkillFile, reply)
	case *v1.Command_ListSessions:
		var items v1.Sessions
		limit := int(op.ListSessions.GetLimit())
		if limit == 0 {
			limit = 50
		}
		include := op.ListSessions.GetIncludeRequest()
		values, next, cause := a.Service.Sessions(ctx, op.ListSessions.GetCursor(), limit, include)
		items.NextCursor = next
		err = cause
		for _, value := range values {
			taskID := a.Service.SessionActivity(value.ID)
			item := &v1.Session{Id: value.ID, ProjectRoot: value.ProjectRoot, DisplayRoot: value.DisplayRoot, Summary: value.Summary, Updated: value.Updated, Unavailable: value.Unavailable, RunningTaskId: taskID}
			if include {
				item.LastRequest, item.RequestImage = value.LastRequest, value.RequestImage
				if value.RequestClipped && a.RedactPreview != nil {
					item.LastRequest = a.RedactPreview(item.LastRequest)
				}
			}
			items.Items = append(items.Items, item)
		}
		reply.Result = &v1.Reply_Sessions{Sessions: &items}
	case *v1.Command_SelectSession:
		value, cause := a.Service.Select(ctx, op.SelectSession.GetSessionId(), op.SelectSession.GetCreate())
		err = cause
		reply.Result = &v1.Reply_State{State: snapshot(value)}
	case *v1.Command_CloseSession:
		err = a.Service.CloseSession(ctx, op.CloseSession.GetSessionId())
	case *v1.Command_State:
		request := op.State
		var value server.Snapshot
		if request.GetDefaultModel() {
			if request.GetSessionId() != "" || request.GetTaskId() != "" || request.GetAfterTask() != "" || request.GetLimit() != 0 {
				err = faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerPageInvalid)
				break
			}
			value, err = a.Service.DefaultModel(ctx)
		} else {
			value, err = a.Service.StatePage(ctx, request.GetSessionId(), request.GetTaskId(), request.GetAfterTask(), int(request.GetLimit()))
		}
		reply.Result = &v1.Reply_State{State: snapshot(value)}
	case *v1.Command_History:
		limit := int(op.History.GetLimit())
		if limit == 0 {
			limit = 32
		}
		values, cursor, cause := a.Service.History(ctx, op.History.GetSessionId(), op.History.GetBefore(), limit)
		err = cause
		page := &v1.HistoryPage{Before: cursor}
		for _, value := range values {
			page.Items = append(page.Items, historyItem(value))
			page.Through = max(page.Through, value.Sequence)
		}
		reply.Result = &v1.Reply_History{History: page}
	case *v1.Command_SearchHistory:
		page, cause := a.searchHistory(ctx, op.SearchHistory)
		err = cause
		reply.Result = &v1.Reply_HistoryMatches{HistoryMatches: page}
	case *v1.Command_Detail:
		page, cause := a.readDetail(ctx, op.Detail)
		err = cause
		reply.Result = &v1.Reply_Detail{Detail: page}
	case *v1.Command_SetModel:
		r := op.SetModel
		settings := modelSettings(r)
		if r != nil {
			settings.Thinking, settings.Effort = r.Thinking, r.ReasoningEffort
			settings.Remember, settings.DefaultModel = r.Remember, r.DefaultModel
		}
		value, cause := a.Service.SetModel(ctx, settings)
		err = cause
		reply.Result = &v1.Reply_State{State: snapshot(value)}
	case *v1.Command_SetSettings:
		r := op.SetSettings
		var value server.Snapshot
		if r.Language == nil {
			value, err = a.Service.Configure(ctx, r.GetSessionId(), server.ExecutionSettings{Team: r.Team, Swarm: r.Swarm, SwarmConcurrency: r.SwarmConcurrency})
		} else if r.Team != nil || r.Swarm != nil || r.SwarmConcurrency != nil {
			err = faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerChangeExactlyOneSettingPerCommand)
		} else {
			value, err = a.Service.SetLanguage(ctx, r.GetLanguage())
		}
		reply.Result = &v1.Reply_State{State: snapshot(value)}
	case *v1.Command_Start:
		r := op.Start
		if r.GetHostContext() != nil && a.Host == nil {
			return a.errorReply(cmd.GetId(), faults.New(diagcatalog.Unavailable, diagcatalog.HostUnavailable)), nil
		}
		hostCtx, hostErr := bindHostContext(ctx, r.GetHostContext())
		if hostErr != nil {
			return a.errorReply(cmd.GetId(), hostErr), nil
		}
		value, cause := a.Service.StartAttachments(hostCtx, r.GetSessionId(), r.GetKey(), r.GetText(), r.GetAttachmentIds(), r.GetPaths())
		err = cause
		reply.Result = &v1.Reply_Task{Task: task(value)}
	case *v1.Command_TaskStatus:
		value, cause := a.Service.TaskStatus(ctx, op.TaskStatus.GetTaskId())
		err = cause
		reply.Result = &v1.Reply_Task{Task: task(value)}
	case *v1.Command_Cancel:
		err = a.Service.Cancel(op.Cancel.GetTaskId())
	case *v1.Command_Steer:
		r := op.Steer
		err = a.Service.SteerPaths(ctx, r.GetTaskId(), r.GetText(), r.GetPaths())
	default:
		reply, err = a.applicationCall(ctx, cmd)
	}
	if err != nil {
		return a.errorReply(cmd.GetId(), err), nil
	}
	a.projectHostState(reply.GetState())
	a.sanitize(reply)
	return reply, nil
}

func (a *API) errorReply(id string, err error) *v1.Reply {
	if !validCorrelation(id) {
		id = ""
	}
	code := diagcatalog.NativeCode(faults.Code(err))
	message := faults.PublicMessage(err, a.Redact)
	reply := &v1.Reply{Id: id, Result: &v1.Reply_Error{Error: &v1.Error{Code: code, Message: textPreview(message)}}}
	a.projectHostState(reply.GetState())
	a.sanitize(reply)
	return reply
}

// Control commands must stay available when read budgets are full.
func (a *API) admitCommand(cmd *v1.Command) (func(), error) {
	switch cmd.GetOperation().(type) {
	case *v1.Command_EditorProbe, *v1.Command_EditorRead, *v1.Command_EditorSave, *v1.Command_History, *v1.Command_SearchHistory, *v1.Command_Detail, *v1.Command_HistoryImage, *v1.Command_PreviewFile:
		weight := int64(2)
		if cmd.GetHistory() != nil || cmd.GetHistoryImage() != nil {
			weight = 1
		}
		release, ok := a.readLimit().Try(weight)
		if !ok {
			return nil, faults.New(diagcatalog.ResourceExhausted, diagcatalog.ServerOriginalReadBusy)
		}
		return release, nil
	case *v1.Command_LookupMutation, *v1.Command_SuggestSkills, *v1.Command_BrowseFolders, *v1.Command_DiagnoseModel, *v1.Command_ListSessions, *v1.Command_ListTasks, *v1.Command_ListSkills, *v1.Command_GetSkill, *v1.Command_ReadSkillFile, *v1.Command_Directory, *v1.Command_DiscoverModels, *v1.Command_SessionUsage, *v1.Command_AllUsage:
		release, ok := a.browseLimit().Try(1)
		if !ok {
			return nil, faults.New(diagcatalog.ResourceExhausted, diagcatalog.ServerBrowseBusy)
		}
		return release, nil
	}
	return nil, nil
}
