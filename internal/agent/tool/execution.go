// Purpose: Define prepared tool execution and observed outcomes.
// Pattern: Consumer-owned execution contract.
// Usage: Local adapters satisfy Executor and Execution; the task loop consumes them.
// Related: internal/tools/local/executor.go, internal/agent/run/execute.go, internal/skills/instruction/document.go.

package tool

import (
	"context"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

// Preparation describes the frozen target and presentation of one operation.
type Preparation struct {
	Name, Target, Preview string
	Diff, Unchanged       bool
	UnresolvedWrite       bool
	Paths                 []string
}

type LineChange struct {
	OldStartLine, OldEndLine, NewStartLine, NewEndLine int
	Removed                                            bool
}

type FileChange struct {
	Lines                     []LineChange `json:",omitempty"`
	Action, Path, Destination string
	BeforeDigest, AfterDigest string
}

// Effect is a public receipt from the operation owner. Target is a task
// number or peer name, never raw arguments, file data or a message body.
type Effect struct {
	Kind   string `json:"kind"`
	Count  uint32 `json:"count,omitempty"`
	Target string `json:"target,omitempty"`
}

// Await returns the observation and its confirmed public outcome after VM release.
type Await func(context.Context) (json.RawMessage, *Effect, error)

type Result struct {
	Effect   *Effect `json:"-"`
	ReadPath string  `json:"-"` // Resolved by the file owner, never inferred from display text.
	// Await resumes a pending observation after the script VM and leases close.
	Await Await `json:"-"`
	// Skill is the already-read instruction result, retained only for this request.
	Skill  *instruction.Document `json:"-"`
	Source *source.Public        `json:"source,omitempty"`
	Images []media.Image
	// Original captures are committed on events, never in small result archives.
	Capture  json.RawMessage `json:"-"`
	Versions map[string]string
	Target   string
	Started  bool
	// StartedKnown distinguishes an observed non-start from an uncertain external effect.
	StartedKnown bool `json:"-"`
	Failure      *faults.Failure
	Process      *ProcessOutcome
	Content      json.RawMessage
	Summary      string
	Failed       bool
	Changes      []FileChange
}

type Execution interface {
	Preparation() Preparation
	Execute(context.Context) (Result, error)
}

type Executor interface {
	Definitions() []Definition
	Prepare(context.Context, policy.Scope, Call) (Execution, error)
}

// CallArgumentValidator can reuse decoding during argument-only admission.
type CallArgumentValidator interface {
	ValidateCallArguments(Call, Definition) error
}

// BatchPlan bounds effect execution separately from temporary candidate preparation.
type BatchPlan struct {
	Count                  int
	PreparationConcurrency int
}
