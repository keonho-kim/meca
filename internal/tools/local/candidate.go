// Purpose: Freeze file-specific change content and change previews before execution.
// Pattern: Change candidate preparation.
// Usage: Prepare calls prepareChange for writes and edits after access classification.
// Related: internal/tools/local/prepare.go, internal/tools/local/change_preview.go.
package local

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/textedit"
)

func (op *fileOperation) prepareChange() error {
	var err error
	var before []byte
	extra := 0
	if op.spec.Name == "append_file" {
		extra = len(op.input.Content)
	}
	op.original, before, err = captureWithSpace(op.source, true, extra)
	if err != nil {
		return err
	}
	if !op.executor.observed.matches(op.source, op.original, op.executionID) {
		return staleFile()
	}
	if op.spec.Name != "write_file" && !op.original.exists {
		return faults.Errorf(diagcatalog.LocalPathNotFound)
	}

	if op.original.exists && op.original.info.IsDir() {
		return faults.Errorf(diagcatalog.LocalTargetIsADirectory)
	}
	switch op.spec.Name {
	case "edit_file":
		op.replacement, op.editSpans, err = textedit.Replace(op.source.absolute, before, op.input.OldText, op.input.NewText, op.executor.redactRange)
	case "patch_file":
		op.replacement, op.editSpans, err = textedit.Patch(before, op.input.Content)
	case "append_file":
		// captureWithSpace owns this backing array. Extending it preserves the
		// before slice for previews and avoids a second full-sized buffer.
		op.replacement = append(before, op.input.Content...)
	default:
		op.replacement = []byte(op.input.Content)
	}
	if err != nil {
		return err
	}
	if err := op.preparePreview(before, op.replacement); err != nil {
		return err
	}
	// Execution owns the frozen bytes; decoded arguments are no longer needed.
	op.input.Content, op.input.OldText, op.input.NewText = "", "", ""
	return nil
}
