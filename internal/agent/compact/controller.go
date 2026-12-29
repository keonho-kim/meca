// Purpose: Compact a bounded projection of archived dialogue locally or with one summary and atomically publish a validated memory revision.
// Pattern: Use Case.
// Usage: The runtime refreshes at decision boundaries and receives a start notification before preparation.
// Related: internal/agent/compact/types.go, internal/agent/compact/context.go, internal/storage/sqlite/memory.go.
package compact

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Controller struct {
	Occupancy              Occupancy
	projectedInput         int64
	coldProjection         bool
	ProjectedSpan          func(int) (int64, bool)
	ProjectedTail          func(int) (int, bool)
	unproductiveThrough    int64
	ContextWindow          int
	Inference              *inference.Settings
	Repository             Repository
	Session, Model, Prompt string
	Settings               Settings
	Redact                 func(string) string
	ActiveRequest          string
	pinnedText             string
	memory                 Memory
	loaded                 bool
}

type compactionMode uint8

const (
	thresholdCompaction compactionMode = iota
	capacityCompaction
	manualCompaction
)

func (c *Controller) Observe(ctx context.Context, count TokenCount) error {
	return c.Repository.AddContextTokens(ctx, c.Session, count)
}

// Refresh checks the current input when tokenization is available and otherwise uses the saved estimate.
func (c *Controller) Refresh(ctx context.Context, budget modelapi.InputBudget, started func(modelapi.ContextMeasurement) error, generate Generate) (bool, error) {
	if budget.LiveWindow {
		c.ContextWindow = budget.Window
	} else {
		c.observeWindow(budget.Window)
	}
	if c.ContextWindow == 0 {
		return false, nil
	}
	budget.Window = c.ContextWindow
	input := modelapi.ContextMeasurement{Input: int64(budget.InputTokens), Source: "tokenizer", OutputBudget: budget.OutputTokens, CompactThreshold: Trigger(budget)}
	// A small, uncalibrated projection cannot disprove the last recorded
	// occupancy, especially after restoring a session with attachments.
	if input.Input == 0 && c.projectedInput > 0 && (!c.coldProjection || c.projectedInput >= int64(input.CompactThreshold)) {
		input.Input, input.Source = c.projectedInput, "estimate"
	}
	return c.refresh(ctx, started, generate, thresholdCompaction, input)
}

func (c *Controller) observeWindow(window int) {
	if window > 0 && (c.ContextWindow == 0 || window < c.ContextWindow) {
		c.ContextWindow = window
	}
}

// Compact responds to a confirmed context-capacity failure at a safe boundary.
func (c *Controller) Compact(ctx context.Context, failure modelapi.ContextLimitError, started func(modelapi.ContextMeasurement) error, generate Generate) (bool, error) {
	c.observeWindow(failure.Capacity)
	source := "provider"
	if failure.Tokenized {
		source = "tokenizer"
	}
	return c.refresh(ctx, started, generate, capacityCompaction, modelapi.ContextMeasurement{Input: int64(failure.Input), Source: source, OutputBudget: failure.RequestedOutput})
}

// CompactNow summarizes eligible history on an idle conversation's explicit request.
func (c *Controller) CompactNow(ctx context.Context, started func(modelapi.ContextMeasurement) error, generate Generate) (bool, error) {
	return c.refresh(ctx, started, generate, manualCompaction, modelapi.ContextMeasurement{})
}

// Load restores the last summary before the agent assembles a request.
func (c *Controller) Load(ctx context.Context) error {
	if c.loaded {
		return nil
	}
	if err := c.Settings.Check(); err != nil {
		return err
	}
	if c.Repository == nil || c.Redact == nil {
		return faults.Errorf(diagcatalog.CompactCompactionDependenciesAreRequired)
	}
	if err := prompt.CheckTemplate(c.Prompt); err != nil {
		return err
	}
	memory, err := c.Repository.Memory(ctx, c.Session)
	if err != nil {
		return err
	}
	if err := memory.Check(c.Settings.MaxSummaryBytes); err != nil {
		return err
	}
	c.memory, c.loaded = memory, true
	return nil
}

func (c *Controller) refresh(ctx context.Context, started func(modelapi.ContextMeasurement) error, generate Generate, mode compactionMode, input modelapi.ContextMeasurement) (bool, error) {
	if generate == nil {
		return false, faults.Errorf(diagcatalog.CompactCompactionDependenciesAreRequired)
	}
	if err := c.Load(ctx); err != nil {
		return false, err
	}
	window := c.ContextWindow
	threshold := input.CompactThreshold
	if mode == thresholdCompaction && input.Input > 0 && input.Input < int64(threshold) {
		return false, nil
	}
	mark, err := c.Repository.MemoryWatermark(ctx, c.Session, c.memory.UsageThrough)
	if err != nil {
		return false, err
	}
	if mode == thresholdCompaction && input.Input <= 0 && mark.Tokens < int64(threshold) {
		return false, nil
	}
	keep := 0
	if mode != manualCompaction {
		keep = c.Settings.RecentTokens(window)
		if rejectedOutput := input.OutputBudget; mode == capacityCompaction && window > 0 && rejectedOutput > 0 {
			keep = min(keep, max(1, (window-rejectedOutput)/2))
		}
	}
	boundary, err := c.tailBoundary(ctx, mark.Timeline, c.Occupancy.TextBytes(keep))
	// A rejected request can be shorter than the preferred recent tail in bytes.
	// Keep the newest complete group, then compact only the eligible prefix.
	if err == nil && mode == capacityCompaction && boundary <= c.memory.Through && keep > 0 {
		boundary, err = c.Repository.CompactionBoundary(ctx, c.Session, mark.Timeline, 1)
	}
	if err != nil {
		return false, err
	}
	if boundary < 0 || boundary > mark.Timeline {
		return false, faults.Errorf(diagcatalog.CompactInvalidCompactionSourceBoundary)
	}
	if boundary <= c.memory.Through || mode == thresholdCompaction && boundary <= c.unproductiveThrough {
		return false, nil
	}
	visible, measured, err := c.visiblePrefix(ctx, boundary)
	if err != nil || mode == thresholdCompaction && measured && visible == 0 {
		return false, err
	}
	next := c.memory
	previous := c.Redact(next.Markdown)
	budget, err := c.budget(previous)
	if err != nil {
		return false, err
	}
	if started != nil {
		input.Window = window
		if input.Input <= 0 {
			input.Input, input.Source = mark.Tokens, "watermark"
			if mark.Estimated {
				input.Source = "watermark_estimate"
			}
		}
		if err := started(input); err != nil {
			return false, err
		}
	}
	// Keep a summary-sized slice of evidence alongside required instructions.
	optional := min(budget.sourceBytes, max(8192, window*summaryPercent/100))
	sources := sourceBuffer{limit: budget.sourceBytes, optional: optional}
	if err := c.collect(ctx, &next, boundary, &sources); err != nil {
		return false, err
	}
	if sources.entries.Len() == 0 {
		c.unproductiveThrough = boundary
		return false, nil
	}
	if mode != manualCompaction && measured && sources.fitsLocally(previous, visible, c.Settings.MaxSummaryBytes, window) {
		next.Markdown = sources.memo(previous)
	} else {
		next.Markdown, err = c.summarizeSources(ctx, generate, previous, &sources, budget)
		if err != nil {
			return false, err
		}
		if measured && mode == thresholdCompaction && int64(len(next.Markdown)) >= visible+int64(len(previous)) {
			c.unproductiveThrough = boundary
			return false, nil
		}
	}
	c.unproductiveThrough = 0
	next.Revision++
	next.Through = boundary
	next.UsageThrough = mark.Usage
	if err = next.Check(c.Settings.MaxSummaryBytes); err != nil {
		return false, err
	}
	if err = c.Repository.InstallMemory(ctx, c.Session, c.memory.Revision, next); err != nil {
		return false, err
	}
	c.memory = next
	c.Occupancy = Occupancy{}
	c.projectedInput = 0
	c.pinnedText = ""
	if next.Pinned > 0 {
		c.pinnedText = c.ActiveRequest
	}
	return true, nil
}
func (c *Controller) Context() (string, int64) {
	if c.memory.Revision == 0 {
		return "", c.memory.Through
	}
	return c.memory.Markdown, c.memory.Through
}
