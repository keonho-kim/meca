// Purpose: Compose identical agent requests from configured settings and a selected session/model.
// Pattern: Application factory with explicit consumer-owned I/O contracts.
// Usage: TUI task submission and cmd/meca headless submission call New.
// Related: internal/agent/session/request.go, internal/tui/session/tasks.go, cmd/meca/headless.go.
package agentrequest

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/run"
	agentsession "github.com/keonho-kim/meca/internal/agent/session"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

type Tools interface {
	toolapi.Executor
	ProjectInstructions(context.Context) (string, error)
}

type Runtime struct {
	Config      config.Config
	Selection   connection.Selection
	Session     sessionstate.Session
	Tools       Tools
	Skills      *skills.Reader
	Store       agentsession.Store
	Vault       *credentials.Vault
	LoadPrompts func() (prompt.Templates, error)
}

func (o *Options) BindInput(ctx context.Context, r input.Request, exists func(context.Context, string) bool) {
	o.Text, o.Images, o.CompactOnly = r.Resolve(ctx, exists), r.Images, r.CompactOnly
}

type Options struct {
	InteractiveChild   bool
	Board              *channel.Client
	WorkDirectory      string
	Meter              *usage.Request
	EncodingBudget     run.EncodingBudget
	SkillCatalog       func(*skills.Reader) string
	AssignmentsChanged func(work.AssignmentUpdate)
	ChildUsageChanged  func(bool)
	ModelWaiting       func()
	Host               *host.Context
	SkillReads         []instruction.Document
	TeamSize           int
	RestoreTeam        bool
	Delegated          bool
	Generator          modelapi.Generator
	Runtime
	PollSteering  func() []string
	SteeringReady <-chan struct{}
	Text          string
	Images        []media.Image
	CompactOnly   bool
}

func New(options Options) agentsession.Request {
	selected := options.Selection
	window := options.Config.ContextLength
	if selected.Details != nil && selected.Details.ContextWindow > 0 {
		window = connection.EffectiveContextLength(window, selected.Details.ContextWindow)
	}
	parameters := options.Config.InferenceSettings()
	var thinking *bool
	if selected.Thinking != nil {
		value := *selected.Thinking
		thinking = &value
	}
	runner := run.Runner{Board: options.Board, Meter: options.Meter, EncodingBudget: options.EncodingBudget, AcquireModel: modelSlots.forRequest(selected.Connection, options),
		Images:     options.Images,
		SkillReads: options.SkillReads,
		Delegated:  options.Delegated,
		ImageInput: selected.Details != nil && selected.Details.ImageInput.Supported(),
		Generator:  options.Generator, Tools: options.Tools, Journal: options.Store,
		Session: options.Session.ID, ProjectRoot: options.Session.ProjectRoot,
		Model: selected.Model, Provider: selected.Connection.ID, Pricing: selected.Pricing(),
		Thinking: thinking, ThinkingSupported: selected.ThinkingSupported, ReasoningEffort: selected.Effort(), Scope: policy.System, Limits: options.Config.Loop, Inference: &parameters,
		Redact: options.Vault.Redact, RedactionVersion: options.Vault.RedactionVersion,
		NewStreamMask: options.Vault.NewStreamMask, NewChunkMask: options.Vault.NewChunkMask,
		PollSteering: options.PollSteering, SteeringReady: options.SteeringReady,
	}

	if options.Skills != nil {
		runner.Skills = options.Skills
		runner.DiscoverSkills = options.Skills.ModelCatalog
		if catalog := options.SkillCatalog; catalog != nil {
			reader := options.Skills
			runner.DiscoverSkills = func(context.Context) string { return catalog(reader) }
		}
	}
	instructions := options.Tools.ProjectInstructions
	if options.Host != nil {
		original := instructions
		note := host.Instructions(*options.Host)
		instructions = func(ctx context.Context) (string, error) {
			value, err := original(ctx)
			return value + note, err
		}
	}
	return agentsession.Request{
		Runner: runner, Store: options.Store, Text: options.Text, ContextWindow: window,
		Compaction: options.Config.Compaction.Settings, LoadPrompts: options.LoadPrompts,
		CompactOnly: options.CompactOnly, ProjectInstructions: instructions,
	}
}
