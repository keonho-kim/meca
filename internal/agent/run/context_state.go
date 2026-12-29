// Purpose: Own selected history, skill instructions, projections and reservations for one execution.
// Pattern: Plain request-owned state with explicit collaborators.
// Usage: The serial execution loop admits, releases and projects this working context.
// Related: internal/agent/run/context_memory.go, internal/agent/run/context.go, internal/agent/run/skill_retention.go.
package run

import (
	contextbuild "github.com/keonho-kim/meca/internal/agent/context"
	"github.com/keonho-kim/meca/internal/agent/context/representation"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

type contextState struct {
	promptChecked          bool
	catalogBytes           int64
	contextMemory          *processmemory.ContextLease
	projection             contextbuild.Projection
	toolRepresentation     *representation.Selector
	observationReadThrough int
	resultAllowance        int
	webFetchUserInput      string
	historyLoaded          bool
	insertedPin            bool
	system                 string
	definitions            []toolapi.Definition
	codeDefinition         toolapi.Definition
	bindings               *codemode.Bindings
	messages               []modelapi.Message
	skillCatalog           string
	guidance               retainedSkills
	historyBytes           int64
	reservedBytes          int64
	explicitSkills         []string
	memoryContext          string
}
