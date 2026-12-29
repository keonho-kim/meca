// Purpose: Bind browser operations to observed-page checks, credential redaction and vision contracts.
// Pattern: Prepared local tool adapter over a session-owned browser.
// Usage: Executor.Prepare dispatches browser calls here.
// Related: internal/tools/browser/session.go, internal/tools/local/catalog/browser.go.
package local

import (
	"context"
	"encoding/json"
	"errors"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/imagefile"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

type browserOperation struct {
	operation
	request browser.Request
	address string
}

func (op *browserOperation) prepareBrowser() error {
	if op.scope != policy.System {
		return fault.Errorf(diag.BrowserScope)
	}
	in := op.input
	op.request = browser.Request{Action: in.Action, URL: in.URL, Target: in.Target, Value: in.Value, Direction: in.Direction, View: in.View, Selector: in.Selector, Cursor: in.Cursor, Width: in.Width, Height: in.Height, Pixels: in.Pixels, Depth: in.Depth}
	if op.spec.Name == "browser_inspect" && in.Action != "" || op.spec.Name == "browser_action" && (in.View != "" || in.Cursor != "") {
		return fault.Errorf(diag.BrowserInput, diag.Text(diag.BrowserWrongTool))
	}
	if in.Path != "" {
		if op.executor.redact(in.Path) != in.Path {
			return fault.Errorf(diag.LocalToolArgumentsContainAProtectedCredential)
		}
		relative, err := op.executor.boundary.ProjectPath(in.Path)
		if err != nil {
			return err
		}
		op.request.Path, op.request.Project = relative, op.executor.projectRoot
	}
	if err := op.request.Validate(); err != nil {
		return err
	}
	op.address = op.executor.browser.Current()
	op.preparation.Target = op.executor.redact(op.address)
	if in.Path != "" {
		op.preparation.Target = op.request.Path
	} else if in.Action == "open" {
		op.preparation.Target = op.executor.redact(in.URL)
	}
	if err := op.checkInteractionPage(); err != nil {
		return err
	}
	preview, err := json.Marshal(struct {
		Action, URL, Target, Value, Direction string
		Pixels, Width, Height                 int
	}{in.Action, op.preparation.Target, in.Target, in.Value, in.Direction, in.Pixels, in.Width, in.Height})
	if err != nil {
		return err
	}
	op.preparation.Preview = op.executor.redact(string(preview))
	return nil
}

// checkInteractionPage binds interactions to the page observed during preparation.
func (op *browserOperation) checkInteractionPage() error {
	if !op.request.Interaction() {
		return nil
	}
	if op.address == "" {
		return fault.Errorf(diag.BrowserClosed)
	}
	return nil
}

func (op *browserOperation) Execute(ctx context.Context) (tool.Result, error) {
	if err := op.claim(ctx); err != nil {
		return tool.Result{}, err
	}
	if op.request.View == "screenshot" && !op.executor.skillImageInput.Load() {
		return tool.Result{}, fault.Errorf(diag.BrowserImage)
	}
	if op.request.Path != "" {
		if _, err := op.executor.resolve(policy.Directory, op.request.Path); err != nil {
			return tool.Result{}, err
		}
	}
	page, err := op.executor.browser.Run(ctx, op.request, op.address)
	if errors.Is(err, surface.Busy) {
		return tool.Result{Summary: diag.Text(diag.SurfaceBusy), Content: []byte(`{"busy":true}`)}, nil
	}
	if err != nil {
		return tool.Result{}, err
	}
	defer page.Close()
	result := tool.Result{Summary: op.spec.Label}
	if len(page.Image) > 0 {
		image, err := imagefile.Decode(ctx, "browser-viewport.png", page.Image)
		if err != nil {
			return tool.Result{}, err
		}
		result.Images = append(result.Images, image)
	}
	result.Content, err = json.Marshal(page)
	return result, err
}
