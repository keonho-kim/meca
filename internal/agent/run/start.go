// Purpose: Assemble request instructions, declared capabilities and owned runtime resources.
// Pattern: Execution composition boundary.
// Usage: Runner.Run receives the prepared execution and releases its scoped generator last.
// Related: internal/agent/prompt/prompt.go, internal/tools/codemode/catalog.go, internal/agent/run/emitter.go.
package run

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/keonho-kim/meca/internal/agent/media"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/presentation"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/agent/usage"
	"github.com/keonho-kim/meca/internal/agent/work"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

func (r Runner) start(ctx context.Context, input string, emit func(runrecord.Event) error, started time.Time) (*execution, func(), error) {
	var err error
	// The coordinator is the parent's only executor. No local executor is
	// reachable through validation, preparation or command collection.
	if r.Delegation != nil {
		r.Tools = r.Delegation
	}
	if r.Generator == nil || r.Tools == nil || r.Journal == nil || r.Redact == nil || emit == nil {
		return nil, nil, faults.Errorf(diagcatalog.RunExecutionDependenciesAreRequired)
	}
	if r.PreviousRun != nil {
		if err := r.PreviousRun.Check(); err != nil {
			return nil, nil, err
		}
	}
	if err = r.Scope.Check(); err != nil {
		return nil, nil, err
	}
	if r.Inference != nil {
		if err := r.Inference.Check(); err != nil {
			return nil, nil, err
		}
	}
	limits, err := r.checkedLimits()
	if err != nil {
		return nil, nil, err
	}
	templates := prompt.Defaults()
	if r.Prompts != nil {
		templates = *r.Prompts
	}
	if r.Board != nil && r.Board.Branch != "" {
		templates.System = prompt.ForAssignment(templates.System)
	}
	system, err := prompt.Compose(templates.System, r.ProjectInstructions)
	if err != nil {
		return nil, nil, err
	}
	if r.Board != nil {
		// A delegated Single receives its name with the private assignment.
		// Team members share that input, so each still needs its own identity.
		if !r.Delegated || r.OnAnswer != nil {
			system += "\n\nYour name here is " + r.Board.Name + "."
		}
	}
	if r.Delegated && r.ProjectInstructions == "" {
		system += "\nNo project-root AGENTS.md instructions at startup."
	}
	if r.OnAnswer != nil || r.Delegated {
		if workspace, ok := r.Tools.(interface{ MissingGitMarker() bool }); ok && workspace.MissingGitMarker() {
			system += "\nAt startup, project_root has no .git entry. A parent worktree is possible."
		}
	}
	if support, ok := r.Generator.(interface{ ImageInputSupported() bool }); ok {
		r.ImageInput = r.ImageInput && support.ImageInputSupported()
	}
	if err := media.CheckInput(r.Images); err != nil {
		return nil, nil, err
	}
	if len(r.Images) > 0 && !r.ImageInput {
		return nil, nil, faults.New(diagcatalog.FailedPrecondition, diagcatalog.MediaImageInputUnavailable)
	}
	release := r.scopeGenerator()
	var definitions []toolapi.Definition
	if r.Delegation == nil {
		definitions = imageDefinitions(r.Tools.Definitions(), r.ImageInput)
		setSkillImageInput(r.Tools, r.ImageInput)
	}
	s := r.newExecution(ctx, limits, emit, started)
	s.context.system, s.context.definitions = system, definitions
	digest := sha256.Sum256([]byte(r.ProjectInstructions))
	s.checkpoint.Objective = r.Redact(input)
	s.checkpoint.InstructionsDigest = fmt.Sprintf("%x", digest)
	if r.PreviousRun != nil {
		for _, file := range r.PreviousRun.Work.Files {
			file.Changed = false
			s.checkpoint.Work.Files = append(s.checkpoint.Work.Files, file)
		}
	}
	s.context.contextMemory = processmemory.NewContextLease()
	s.replyMemory = processmemory.NewReplyLease()
	if err := s.refreshCodeDefinition(); err != nil {
		s.context.contextMemory.Close()
		s.replyMemory.Close()
		release()
		return nil, nil, err
	}
	return s, func() { s.context.contextMemory.Close(); s.replyMemory.Close(); release() }, nil
}

func (r Runner) newExecution(ctx context.Context, limits Limits, emit func(runrecord.Event) error, started time.Time) *execution {
	id := "run_" + rand.Text()
	if r.Meter == nil {
		r.Meter = usage.New(started)
	}
	mode := work.Single
	if r.Delegation != nil {
		mode = work.Swarm
	}
	attempt := runrecord.CurrentTask(runrecord.BeginTask(ctx, mode, r.PreviousRun))
	s := &execution{runner: r, limits: limits, statistics: r.Meter,
		checkpoint: runrecord.Checkpoint{ID: id, Task: attempt, Status: runrecord.Running, Phase: "decision"}}
	_, s.order = presentation.Scope(ctx)
	send := newRunEmitter(ctx, r.Journal, r.Session, id, emit)
	s.emit = func(event runrecord.Event) error {
		event = s.present(event)
		if event.Presentation == "" && (event.Kind == "retry" || event.Kind == "compaction_started" || event.Kind == "compaction_finished") {
			event.Presentation = s.order.Next()
		}
		return send(event)
	}
	return s
}

// EncodingBudget shares a 16 MiB retention allowance across related runs.
// Workers that cannot claim a share still run with caching disabled.
type EncodingBudget struct{ permits chan struct{} }

const encodingShare = 2 << 20

func NewEncodingBudget() EncodingBudget {
	return EncodingBudget{permits: make(chan struct{}, (16<<20)/encodingShare)}
}

func (r *Runner) scopeGenerator() func() {
	if budget := r.EncodingBudget.permits; budget != nil {
		if scoped, ok := r.Generator.(interface {
			NewRunGeneratorWithBudget(int) (modelapi.Generator, func())
		}); ok {
			size := 0
			select {
			case budget <- struct{}{}:
				size = encodingShare
			default:
			}
			generator, release := scoped.NewRunGeneratorWithBudget(size)
			r.Generator = generator
			return func() {
				release()
				if size > 0 {
					<-budget
				}
			}
		}
	}
	if scoped, ok := r.Generator.(interface {
		NewRunGenerator() (modelapi.Generator, func())
	}); ok {
		generator, release := scoped.NewRunGenerator()
		r.Generator = generator
		return release
	}
	return func() {}
}
