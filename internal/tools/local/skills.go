// Purpose: Execute skill discovery and reads through the ordinary read-only tool boundary.
// Pattern: Local tool adapter.
// Usage: Prepared skill operations and user/server previews share Skills.
// Related: internal/skills/reader.go, internal/tools/local/prepare.go, internal/tools/skilltool/read.go.
package local

import (
	"context"
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/tools/skilltool"
)

func (e *Executor) Skills() *skills.Reader { return e.skills }

type skillOperation struct{ operation }

func (op *skillOperation) execute(ctx context.Context) (toolapi.Result, error) {
	input := op.input
	if op.scope == policy.Directory && (op.spec.Name == "load_skill" && input.Path != "" || strings.HasPrefix(input.SkillID, "path:")) {
		ctx = skills.WithReadRoot(ctx, op.executor.projectRoot)
	}
	return skilltool.Execute(ctx, op.executor.skills, op.spec, input, op.executor.imageReads, op.executor.skillImageInput.Load())
}

func (e *Executor) SetSkillImageInput(enabled bool) { e.skillImageInput.Store(enabled) }
