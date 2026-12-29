// Purpose: Charge context hydration and model projection to one execution-owned memory reservation.
// Pattern: Runtime resource ownership boundary.
// Usage: Memory refresh and request assembly reserve before allocating model context representations.
// Related: internal/processmemory/lease.go, internal/agent/run/memory.go, internal/agent/run/start.go.
package run

import (
	"context"
	"errors"
	"slices"

	contextbuild "github.com/keonho-kim/meca/internal/agent/context"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

func contextMessageBytes(messages []modelapi.Message) int64 {
	var total int64
	for _, message := range messages {
		total += int64(message.ContextBytes())
	}
	return total
}

func (s *execution) reserveContext(bytes int64) error {
	return s.reserveCopies(bytes, 2)
}

func (s *execution) reclaimReceipts() int64 {
	released := s.context.projection.ReleaseReceipts(s.context.messages)
	s.context.historyBytes -= released
	return released
}

// History restoration also needs decode scratch. The decision owns its wire reservation.
func (s *execution) reserveCopies(bytes, copies int64) error {
	if s.context.contextMemory == nil {
		return nil
	}
	// Account source values and sanitized projections.
	// This logical bound complements input/result budgets; it is not an OS quota.
	base := int64(s.context.projection.WorkBytes() + len(s.context.system) + len(s.context.skillCatalog) +
		len(s.context.memoryContext) + len(s.checkpoint.Objective) + s.context.guidance.bytes)
	size := copies * (bytes + base + s.context.catalogBytes)
	if size == s.context.reservedBytes {
		return nil
	}
	if err := s.context.contextMemory.Resize(size); err != nil {
		if released := s.reclaimReceipts(); released > 0 {
			return s.reserveCopies(max(0, bytes-released), copies)
		}
		if s.context.skillCatalog == "" {
			return err
		}
		s.context.skillCatalog = ""
		return s.reserveCopies(bytes, copies)
	}
	s.context.reservedBytes = size
	return nil
}

func (s *execution) restoreHistory(ctx context.Context) error {
	if s.context.historyLoaded {
		return nil
	}
	var through int64
	if memory := s.runner.Memory; memory != nil {
		if err := memory.Load(ctx); err != nil {
			return err
		}
		s.context.memoryContext, through = memory.Context()
	}
	if err := s.loadContext(ctx, through); err != nil {
		return err
	}
	s.context.historyLoaded = true
	return nil
}

func (s *execution) loadContext(ctx context.Context, through int64) error {
	s.context.messages = nil
	s.context.insertedPin = false
	s.context.historyBytes = 0
	s.context.projection = contextbuild.Projection{}
	if err := s.reserveContext(0); err != nil {
		return err
	}
	reserve := func(bytes int) error { return s.reserveCopies(int64(bytes), 3) }
	messages, err := s.runner.Journal.ContextMessages(ctx, s.runner.Session, through, s.limits.MaxContextBytes, s.runner.ImageInput, reserve)
	if err != nil {
		return errors.Join(err, s.reserveContext(0))
	}
	size := contextMessageBytes(messages)
	if memory := s.runner.Memory; memory != nil {
		text, err := memory.Pinned(ctx)
		if err != nil {
			return err
		}
		if !contextbuild.ContainsRequest(messages, text) {
			pin := modelapi.Message{Role: "user", Content: text}
			size += int64(pin.ContextBytes())
			if err = s.reserveContext(size); err != nil {
				return err
			}
			messages = slices.Insert(messages, 0, pin)
			s.context.insertedPin = true
		}
	}
	s.context.messages = messages
	s.context.historyBytes = size
	s.restoreObservationReads()
	return nil
}

// Rebuild at most once per pressure event. A rejected request may originate
// either in the provider or in local tokenization.
func (s *execution) shedOptionalContext() bool {
	changed := s.context.skillCatalog != "" || s.context.projection.WorkBytes() > 0
	s.context.projection.ReleaseObservations()
	s.context.skillCatalog = ""
	return s.dropDuplicateObservations() || changed
}

// Drop only exact duplicates at the compaction boundary. Preserve both native
// call/result pairs and the most recent full copy in the current model context.
func (s *execution) dropDuplicateObservations() bool {
	const notice = `{"status":"completed","duplicate":true,"notice":"Identical output appears later in this history. Original retained."}`
	seen := make(map[string]struct{})
	changed := false
	for i := len(s.context.messages) - 1; i >= 0; i-- {
		m := &s.context.messages[i]
		if m.Role != "tool" || m.ToolName != "codemode" || len(m.Content) <= len(notice) || len(m.Images) != 0 || m.TransientObservation || !m.AcknowledgesInput {
			continue
		}
		if _, found := seen[m.Content]; !found {
			seen[m.Content] = struct{}{}
			continue
		}
		s.context.historyBytes -= int64(m.ContextBytes())
		m.Content = notice
		s.context.historyBytes += int64(m.ContextBytes())
		s.context.projection.ForgetMessage(i)
		changed = true
	}
	return changed
}
