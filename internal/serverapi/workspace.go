// Purpose: Dispatch workspace and discovery commands into bounded public read values.
// Pattern: Native wire adapter.
// Usage: API.Call delegates workspace operations here after resource admission.
// Related: api/meca/v1/workspace.proto, internal/commands/server/workspace.go.
package serverapi

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/commands/server"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/media/thumbnail"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/provider/connection"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

// Discovery, diagnostics and saving accept the same connection fields.
// Only the save command may attach persistence and reasoning choices.
type modelInput interface {
	GetExternal() *v1.HostReference
	GetSessionId() string
	GetProvider() string
	GetEndpoint() string
	GetModel() string
	GetCredential() string
}

func modelSettings(r modelInput) server.ModelSettings {
	return server.ModelSettings{
		External: hostReference(r.GetExternal()), Session: r.GetSessionId(), Provider: r.GetProvider(),
		Endpoint: r.GetEndpoint(), Name: r.GetModel(), Credential: r.GetCredential(),
	}
}

func wireImage(index int, image media.Metadata) *v1.ImageMetadata {
	return &v1.ImageMetadata{Index: int32(index), Path: image.Path, Mime: image.MIME, Width: int32(image.Width), Height: int32(image.Height), Digest: image.Digest, Bytes: image.Bytes}
}

func (a *API) workspaceCall(ctx context.Context, cmd *v1.Command) (*v1.Reply, error) {
	reply := &v1.Reply{Id: cmd.GetId()}
	switch op := cmd.GetOperation().(type) {
	case *v1.Command_Capabilities:
		used, maximum, err := a.Service.StorageUsage(ctx)
		if err != nil {
			return nil, err
		}
		concurrency, language := a.Service.ServerSettings()
		reply.Result = &v1.Reply_Capabilities{Capabilities: &v1.Capabilities{
			Host: &v1.HostSupport{
				Enabled: a.Host != nil, Protocol: host.Protocol,
				Kinds:    []string{"model.prepare", "model.generate", "model.tokens", "tool.prepare", "tool.execute", "cancel", "release"},
				MaxCalls: host.MaxCalls, MaxRetainedBytes: host.MaxRetainedBytes,
				MaxPayloadBytes: host.MaxPayloadBytes, MaxEventBytes: host.MaxEventBytes,
			},
			ApiVersion: "meca.v1",
			Features: []string{
				"sessions", "tasks", "steering", "team-streams", "cursor-replay",
				"state-pages", "draft-pages", "model-discovery", "workspace-files", "history-images",
				"skills", "language", "command-activity", "resident-memory", "workspaces",
				"delete-session", "editor", "file-watch", "browser-commands", "model-diagnostics",
				"request-lookup", "skill-completion", "tool-execution-identity", "completion-measurements", "editor-probe",
				"file-mutation-receipts", "workspace-reference-events", "history-search", "detail-fields",
			},
			ImageTypes:  []string{"image/png", "image/jpeg", "image/webp", "image/gif", "image/tiff", "image/bmp"},
			ImagePixels: media.MaxPixels, PreviewDecodePixels: 8 << 20, ThumbnailEdge: thumbnail.Edge,
			ImageBytes: media.MaxBytes, InputImageBytes: media.MaxInputBytes, InputImages: media.MaxImages,
			Concurrency: int64(concurrency), StatePageSize: 100, DetailPageBytes: 64 << 10, Language: language,
			RequestRecords: used, RequestCapacity: maximum, EditorBytes: fileview.EditorBytes,
			PromptBytes: server.MaxPromptBytes, CommandBytes: maxRequestBytes,
		}}
	case *v1.Command_Resources:
		value := &v1.Resources{}
		rss, err := processmemory.ResidentBytes()
		if err == nil {
			value.ResidentBytes = &rss
		} else {
			value.ErrorCode = faults.Code(err)
		}
		reply.Result = &v1.Reply_Resources{Resources: value}
	case *v1.Command_Commands:
		values, err := a.Service.Commands(ctx, op.Commands.GetTaskId())
		if err != nil {
			return nil, err
		}
		page := &v1.CommandStates{}
		for _, v := range values {
			var code *int32
			if v.Run.ExitCode != nil {
				value := int32(*v.Run.ExitCode)
				code = &value
			}
			page.Items = append(page.Items, &v1.CommandState{TaskId: v.Task, Agent: v.Agent, Id: v.Run.ID, CallId: v.Run.CallID, Command: textPreview(v.Run.Command), Truncated: len(v.Run.Command) > 16<<10, Status: v.Run.Status, ExitCode: code, ElapsedMillis: v.Run.ElapsedMillis, LastOutputMillis: v.Run.LastOutputMillis})
		}
		reply.Result = &v1.Reply_Commands{Commands: page}
	case *v1.Command_Providers:
		providers := &v1.Providers{}
		for _, p := range connection.Providers() {
			providers.Items = append(providers.Items, &v1.Provider{Id: string(p.Kind), Name: p.Label, Endpoint: p.Endpoint, EnvironmentKey: p.EnvironmentKey()})
		}
		reply.Result = &v1.Reply_Providers{Providers: providers}
	case *v1.Command_DiscoverModels:
		settings := modelSettings(op.DiscoverModels)
		values, err := a.Service.Discover(ctx, settings)
		if err != nil {
			return nil, err
		}
		models := &v1.Models{}
		for _, m := range values {
			options := connection.ReasoningOptions(connection.ProviderKind(settings.Provider), &m)
			var ref *v1.HostReference
			if requested := op.DiscoverModels.GetExternal(); requested != nil && a.Host != nil {
				_, catalog := a.Host.Catalog()
				for _, descriptor := range catalog.Models {
					if descriptor.Info.ID == m.ID && (requested.Ref == "" || requested.Ref == descriptor.Ref) {
						ref = &v1.HostReference{App: catalog.App, Ref: descriptor.Ref, Version: catalog.Version}
						break
					}
				}
			}
			candidate := &v1.ModelCandidate{External: ref, Id: m.ID, ContextWindow: int32(m.ContextWindow), ImageInputState: m.ImageInput.State, ImageInputSupported: m.ImageInput.Supported(), ReasoningOn: options.On, ReasoningOff: options.Off, ReasoningLevels: options.Levels, Notice: m.Notice}
			if m.Listing != nil {
				candidate.CatalogName = m.Listing.Name
				candidate.Recommended = m.Listing.Recommended
				candidate.InputUsdPerMillion = m.Listing.Input
				candidate.OutputUsdPerMillion = m.Listing.Output
			}
			models.Items = append(models.Items, candidate)
		}
		reply.Result = &v1.Reply_Models{Models: models}
	case *v1.Command_Directory:
		r := op.Directory
		if r.Query != nil {
			items, err := a.Service.SuggestPaths(ctx, r.GetQuery())
			if err != nil {
				return nil, err
			}
			page := &v1.DirectoryPage{Path: "."}
			for _, v := range items {
				page.Items = append(page.Items, &v1.FileEntry{Name: v.Name, Directory: v.Directory, Reference: v.Markdown()})
			}
			reply.Result = &v1.Reply_Directory{Directory: page}
			break
		}
		limit := int(r.GetLimit())
		if limit == 0 {
			limit = 100
		}
		value, err := a.Service.Directory(ctx, r.GetPath(), int(r.GetOffset()), limit, r.GetRevision())
		if err != nil {
			return nil, err
		}
		ref, _ := a.Service.FileReference(ctx, r.GetPath())
		page := &v1.DirectoryPage{Path: ref, More: value.More, Revision: value.Revision, NextOffset: r.GetOffset() + int32(limit)}
		for _, v := range value.Entries {
			page.Items = append(page.Items, &v1.FileEntry{Name: v.Name, Directory: v.Directory})
		}
		reply.Result = &v1.Reply_Directory{Directory: page}
	case *v1.Command_PreviewFile:
		value, err := a.previewFile(ctx, op.PreviewFile)
		if err != nil {
			return nil, err
		}
		reply.Result = &v1.Reply_FilePreview{FilePreview: value}
	case *v1.Command_FileSelections:
		paths, err := a.Service.FileSelections(ctx, op.FileSelections.GetSessionId())
		if err != nil {
			return nil, err
		}
		reply.Result = &v1.Reply_FileSelections{FileSelections: &v1.FileSelections{Paths: paths}}
	case *v1.Command_SelectFile:
		r := op.SelectFile
		if err := a.Service.SelectFile(ctx, r.GetSessionId(), r.GetPath(), r.GetSelected()); err != nil {
			return nil, err
		}
		reply.Result = &v1.Reply_Ok{Ok: &v1.EmptyResult{}}
	case *v1.Command_HistoryImage:
		r := op.HistoryImage
		items, _, err := a.Service.History(ctx, r.GetSessionId(), r.GetSequence()+1, 1)
		if err != nil {
			return nil, err
		}
		if len(items) != 1 || items[0].Sequence != r.GetSequence() || r.GetIndex() < 0 || int(r.GetIndex()) >= len(items[0].Images) {
			return nil, faults.New(diagcatalog.NotFound, diagcatalog.ServerImageMissing)
		}
		reply.Result = &v1.Reply_Image{Image: wireImage(int(r.GetIndex()), items[0].Images[r.GetIndex()])}
	case *v1.Command_Draft:
		page, err := a.draftPage(ctx, op.Draft)
		if err != nil {
			return nil, err
		}
		reply.Result = &v1.Reply_Draft{Draft: page}
	case *v1.Command_ListTasks:
		r := op.ListTasks
		limit := int(r.GetLimit())
		if limit == 0 {
			limit = 32
		}
		values, next, err := a.Service.Tasks(ctx, r.GetSessionId(), r.GetCursor(), limit)
		if err != nil {
			return nil, err
		}
		page := &v1.TaskPage{NextCursor: next}
		for _, value := range values {
			page.Items = append(page.Items, task(value))
		}
		reply.Result = &v1.Reply_Tasks{Tasks: page}
	default:
		return nil, faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerapiOneSupportedCommandIsRequired)
	}
	return reply, nil
}
