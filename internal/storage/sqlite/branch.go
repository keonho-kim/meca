// Purpose: Create an independent text conversation from a completed turn without replaying effects.
// Pattern: Bounded read snapshot followed by a single journal commit.
// Usage: The terminal conversation picker supplies a saved source and turn depth.
// Related: internal/storage/sqlite/context.go, internal/storage/sqlite/messages.go.
package sqlite

import (
	"context"
	"errors"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	session "github.com/keonho-kim/meca/internal/storage/session"
)

// Branch counts completed assistant answers backwards from the most recent answer.
func (s *Sessions) Branch(ctx context.Context, from session.Conversation, back int) (result session.Session, err error) {
	source, err := s.OpenRead(ctx, from.ProjectRoot, from.ID)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	if err := source.ClaimSession(); err != nil {
		return result, err
	}
	memory, err := source.Memory(ctx, from.ID)
	if err != nil {
		return result, err
	}
	reservation := processmemory.NewContextLease()
	defer reservation.Close()
	messages, err := source.ContextMessages(ctx, from.ID, memory.Through, 16<<20, false, func(n int) error { return reservation.Resize(int64(n) * 3) })
	if err != nil {
		return result, err
	}
	stop := -1
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m.Role == "assistant" && !m.Incomplete && len(m.Calls) == 0 && strings.TrimSpace(m.Content) != "" {
			if back == 0 {
				stop = i
				break
			}
			back--
		}
	}
	if stop < 0 {
		return result, fault.Errorf(diag.BranchNoTurn)
	}
	var entries []record.Entry
	if memory.Markdown != "" {
		entries = append(entries, record.Entry{Message: &model.Message{Role: "assistant", Content: "Earlier conversation summary:\n" + memory.Markdown}})
	}
	for _, m := range messages[:stop+1] {
		if m.Incomplete || len(m.Calls) > 0 || m.Role != "assistant" && m.Role != "user" || strings.TrimSpace(m.Content) == "" {
			continue
		}
		entries = append(entries, record.Entry{Message: &model.Message{Role: m.Role, Content: m.Content}})
	}
	branch, err := s.Create(ctx, from.ProjectRoot, from.DisplayRoot)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, branch.Close()) }()
	if err := branch.ClaimSession(); err != nil {
		return result, err
	}
	if err := branch.Commit(ctx, branch.session.ID, entries); err != nil {
		return result, err
	}
	if _, err := branch.execWrite(ctx, "UPDATE session_options SET title=? WHERE singleton=1", conversationSummary("Branch · "+from.Summary)); err != nil {
		return result, err
	}
	return branch.session, nil
}
