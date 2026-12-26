// Purpose: Own a frozen file replacement and recheck its target and version before writing.
// Pattern: Concrete prepared file execution.
// Usage: Executor.Prepare returns this execution for write_file and patch_file only.
// Related: internal/tools/local/candidate.go, internal/tools/local/mutations.go, internal/tools/local/operation.go.
package local

import (
	"context"

	resultfmt "github.com/keonho-kim/meca/internal/tools/result"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type fileOperation struct {
	operation
	source      target
	original    version
	replacement []byte
	editSpans   []toolapi.LineChange
}

func (op *fileOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	if err := op.claim(ctx); err != nil {
		return toolapi.Result{}, err
	}
	if err := op.mutable(); err != nil {
		return toolapi.Result{}, err
	}
	if op.preparation.Unchanged {
		if err := op.validatePublication(ctx); err != nil {
			return toolapi.Result{}, err
		}
		op.executor.observed.remember(op.source, "", versionValue(op.original), op.executionID)
		result, err := resultfmt.Encode(struct {
			Path    string `json:"path"`
			Changed bool   `json:"changed"`
		}{op.source.absolute, false}, "File unchanged")
		result.StartedKnown = true
		return result, err
	}
	if _, err := op.currentTarget(op.source); err != nil {
		return toolapi.Result{}, err
	}
	return op.mutate(ctx)
}

func (op *fileOperation) validatePublication(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := op.currentTarget(op.source)
	if err != nil {
		return err
	}
	if op.original.exists {
		now, err := snapshot(current)
		if err != nil {
			return err
		}
		if !sameVersion(op.original, now) {
			return staleFile()
		}
	}
	return ctx.Err()
}

func staleFile() error {
	return &faults.Failure{Code: diagcatalog.StaleTarget, Detail: diagcatalog.Text(diagcatalog.StaleReadRevision), Next: diagcatalog.Text(diagcatalog.LocalReadTheLatestFileAndSubmitA)}
}
