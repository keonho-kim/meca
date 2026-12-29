// Purpose: Attach validated history reads to the current Code Mode execution.
// Pattern: Adapter from a request-owned history reader to script result accounting.
// Usage: executeCode supplies this callback to the isolated history binding.
// Related: internal/agent/recall/reader.go, internal/tools/codemode/history.go.
package run

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/recall"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func (s *execution) history(ctx context.Context, ref, cursor string, budget int, q board.Query) ([]byte, error) {
	runner := s.runner
	journal, _ := runner.Journal.(tool.HistoryReader)
	reader := recall.Reader{
		Journal: journal, Session: runner.Session, Board: runner.Board,
		Redact: runner.Redact, RedactionVersion: runner.RedactionVersion, NewChunkMask: runner.NewChunkMask,
	}
	page, err := reader.Read(ctx, &s.continuation, ref, cursor, budget, q)
	if err != nil {
		return nil, err
	}
	// Record only validated reads, in the order the script saw them.
	if c := s.code; c != nil && ref != "" {
		if page.Origin != "" {
			c.remember(page.Body, page.Origin, nil)
		}
		if c.recall == nil {
			c.recall = new([32]byte)
		}
		*c.recall = callSignature(ref, []byte(cursor), c.recall[:])
	}
	return page.Body, nil
}
