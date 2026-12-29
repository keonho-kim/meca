// Purpose: Deliver worker results in order and apply them only in the session event loop.
// Pattern: Explicit event delivery and state transitions.
// Usage: Agent and connection workers post notices; the terminal loop receives them.
// Related: internal/tui/session/app.go, internal/tui/session/tasks.go, internal/tui/session/model.go.
package session

import (
	"context"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/modelchange"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/fileview"
	modelconn "github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	"github.com/keonho-kim/meca/internal/tui/browser/controller"
	modelsettings "github.com/keonho-kim/meca/internal/tui/settings/model"
)

type notice struct {
	UsageReport     *usageResult
	SwarmChanged    *work.AssignmentUpdate
	ConfigSave      *configSaveResult
	MCPInput        bool
	MCP             *mcpNotice
	LanguageSave    *languageSaveResult
	ImagePaste      *imagePasteNotice
	TextPaste       *textPaste
	Skills          *skillNotice
	Commit          *modelchange.Committed
	Config          *config.Config
	Detail          *detailResult
	PreviewLayout   *controller.LayoutResult
	FileWatch       *controller.WatchResult
	Stream          *streamNotice
	FormRevision    int
	ModelForm       bool
	Diagnostic      bool
	CompactOnly     bool
	History         *historyPage
	Directory       *controller.DirectoryPage
	FileSelection   *fileSelectionResult
	SetupRevision   int
	Clipboard       bool
	RunStatus       runrecord.Status
	FilePreview     *fileview.Preview
	PreviewRevision int
	RememberModel   bool
	credential      string
	Event           *runrecord.Event
	Done            bool
	Err             error
	Client          *httpclient.Client
	Models          []string
	ModelCatalog    map[string]modelsettings.Candidate
	Selection       *modelconn.Selection
}

func (a *app) post(ctx context.Context, n notice) error {
	select {
	case a.events <- n:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// receiveFrame applies the notice once and reports whether the body needs paint.
// Measurement snapshots only change the header; ordered controls keep full paint.
func (a *app) receiveFrame(n notice) bool {
	if n.Stream != nil {
		n.Event, n.Stream = n.Stream.take(), nil
		if n.Event == nil {
			return false
		}
	}
	status := a.status
	a.receive(n)
	if n.Event != nil && n.Event.Statistics == nil && a.status == status {
		switch n.Event.Kind {
		case "model_activity", "usage_progress", "usage", "generation_finished", "tool_input_started":
			return false
		}
	}
	return true
}

func (a *app) receive(n notice) {
	if n.UsageReport != nil {
		a.receiveUsage(n.UsageReport)
		return
	}
	if n.ConfigSave != nil {
		a.receiveConfigSave(n.ConfigSave)
		return
	}
	if n.SwarmChanged != nil {
		if a.team.mode == work.Swarm {
			a.team.hud.Apply(*n.SwarmChanged)
		}
		return
	}
	if n.LanguageSave != nil {
		a.receiveLanguageSave(n.LanguageSave)
		return
	}
	if n.TextPaste != nil {
		a.receiveTextPaste(n.TextPaste)
		return
	}
	if n.ImagePaste != nil {
		a.receiveImagePaste(n.ImagePaste)
		return
	}

	if n.MCPInput {
		a.refreshMCPInput()
		return
	}
	if n.MCP != nil {
		a.receiveMCP(n.MCP)
		return
	}
	if n.Skills != nil {
		a.receiveSkills(n.Skills)
		return
	}
	if n.Detail != nil {
		a.receiveToolDetail(n.Detail)
		return
	}
	if n.PreviewLayout != nil {
		a.receivePreviewLayout(n.PreviewLayout)
		return
	}
	if n.FileWatch != nil {
		a.receiveFileWatch(n.FileWatch)
		return
	}
	if n.Stream != nil {
		if event := n.Stream.take(); event != nil {
			a.receiveRuntime(event)
		}
		return
	}
	if n.History != nil {
		a.receiveHistory(n.History)
		return
	}
	if n.Directory != nil {
		a.receiveDirectory(n.Directory)
		return
	}
	if n.FileSelection != nil {
		a.receiveFileSelection(n.FileSelection)
		return
	}
	if !a.setupResult(&n) {
		return
	}
	if n.Clipboard {
		a.clipboardBusy = false
		if next := a.clipboardNext; next != "" {
			a.clipboardNext = ""
			a.copySelection(next)
			return
		}
		if n.Err != nil {
			a.stopNotice = a.language.Text("Clipboard copy failed: ") + a.opts.Vault.Redact(n.Err.Error())
		} else {
			a.stopNotice = a.language.Text("Copied")
		}
		return
	}
	if n.PreviewRevision > 0 {
		a.receiveFilePreview(n)
		return
	}

	if n.Event != nil {
		a.receiveRuntime(n.Event)
		return
	}
	if n.Done {
		a.finishWorker(n)
	}
}
