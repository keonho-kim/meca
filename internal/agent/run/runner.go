// Purpose: Define one main-agent request, its dependencies, budget usage and result.
// Pattern: Run use case contracts.
// Usage: Session composition supplies Runner dependencies before Run.
// Related: internal/agent/run/run.go, internal/agent/run/limits.go.
package run

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/compact"
	"github.com/keonho-kim/meca/internal/agent/inference"
	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

// Delegation owns the Swarm parent's bounded delegation and child guidance.
type Delegation interface {
	toolapi.CallArgumentValidator
	Pending() bool
	Ready() bool
	BindParent(context.Context) (context.Context, func())
	CheckParent(toolapi.Call, toolapi.Preparation) error
	ParentTools(available []toolapi.Definition, previous bool) (tools []toolapi.Definition, initial bool)
	Await(context.Context) (string, error)
	Close()
	Prepare(context.Context, policy.Scope, toolapi.Call) (toolapi.Execution, error)
	ForwardSkill(instruction.Document)
}

type Runner struct {
	Board                    *channel.Client
	Meter                    *usage.Request
	EncodingBudget           EncodingBudget
	Images                   []media.Image
	Skills                   SkillLoader
	DiscoverSkills           func(context.Context) string
	SharedCatalog            *SharedCatalog
	SkillReads               []instruction.Document
	Delegated                bool
	HideThinking             bool
	ImageInput               bool
	Resume                   bool
	PollSteering             func() []string
	SteeringReady            <-chan struct{}
	PollContext              func(context.Context) (ContextBatch, error)
	BeforeDecision           func()
	ContextObservations      func([]modelapi.Message) string
	Delegation               Delegation
	OnAnswer                 func(context.Context, string) (bool, error)
	AcquireModel             func(context.Context) (func(), error)
	Inference                *inference.Settings
	PreviousRun              *runrecord.Checkpoint
	ReasoningEffort          string
	Generator                modelapi.Generator
	Tools                    toolapi.Executor
	Journal                  Journal
	Session, Model, Provider string
	Pricing                  modelapi.Pricing
	ProjectInstructions      string
	ProjectRoot              string
	Prompts                  *prompt.Templates
	Memory                   *compact.Controller

	Thinking          *bool
	ThinkingSupported bool
	Scope             policy.Scope
	Limits            Limits
	Redact            func(string) string
	RedactionVersion  func() int
	NewStreamMask     func() func(string, bool) string
	NewChunkMask      func() func(string, bool) string
}

// SkillLoader is the request owner's instruction-read I/O boundary. The
// filesystem reader is supplied by application composition, never constructed here.
type SkillLoader interface {
	Load(context.Context, instruction.Selector, bool) (instruction.Document, error)
}
type Result struct {
	MessageRef     runrecord.MessageReference `json:"-"`
	Departed       bool
	End            work.End
	Facts          toolapi.Facts
	Text           string
	Status         runrecord.Status
	HadToolFailure bool
}
type Journal interface {
	// ContextMessages restores selected original messages within the caller's reservation.
	ContextMessages(context.Context, string, int64, int, bool, func(int) error) ([]modelapi.Message, error)
	RecordEvent(context.Context, string, runrecord.Event) error
	Commit(context.Context, string, []runrecord.Entry) error
}
