// Purpose: Execute the chosen conversation mode with text or JSONL presentation and no terminal.
// Pattern: Command use case with an output adapter.
// Usage: cmd/meca supplies the same request dependencies used by the TUI.
// Related: internal/commands/teamrequest/request.go, internal/commands/agentrequest/request.go, cmd/meca/headless.go.
package headless

import (
	"context"
	"encoding/json"
	"io"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func Run(ctx context.Context, service *teamrequest.Service, mode work.Mode, request agentrequest.Options, writer io.Writer, jsonMode bool) error {
	if request.Vault == nil {
		return faults.Errorf(diagcatalog.HeadlessASecretRedactorIsRequired)
	}
	view := output{writer: writer, redact: request.Vault.Redact}
	if jsonMode {
		view.encoder = json.NewEncoder(writer)
	}
	if err := view.begin(request.Session.ID, request.Session.ProjectRoot); err != nil {
		return err
	}
	result, err := teamrequest.Execute(ctx, service, mode, request, view.emit)
	return view.finish(result.Status, result.Text, err)
}
