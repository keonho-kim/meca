// Purpose: Recover model-visible outputs and failure diagnostics without replaying a tool or loading its arguments.
// Pattern: Session-local keyset reader over the event_kind index.
// Usage: Code Mode reads metadata or streams a single masked result by its event sequence.
// Related: internal/agent/tool/history.go, internal/storage/sqlite/original.go, internal/storage/sqlite/tool_detail.go.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

const outputScope = `json_type(e.body,'$.output') IS NOT NULL AND (e.kind='command_finished' OR
 (e.kind='tool_succeeded' AND json_extract(e.body,'$.call.parent_execution_id') IS NOT NULL))`

// A failed native call owns its diagnosis. Its interrupted script is not a second failure.
const readableHistory = `((` + outputScope + `) OR
 (e.kind IN ('tool_failed','tool_interrupted') AND json_type(e.body,'$.call.name')='text'
 AND (e.kind='tool_failed' OR json_type(e.body,'$.call.parent_execution_id') IS NOT NULL
 OR json_type(e.body,'$.error_code') IS NOT NULL)))`

const historyStatus = `CASE
 WHEN e.kind='tool_interrupted' THEN 'interrupted'
 WHEN e.kind='tool_failed' THEN CASE WHEN (json_type(e.body,'$.operation') IS NULL AND json_extract(e.body,'$.output.executed')=0)
 OR json_extract(e.body,'$.output.problem.phase') IN ('parse','preflight') THEN 'rejected' ELSE 'failed' END
 WHEN json_extract(e.body,'$.operation.Process.Status')='exited'
 AND json_extract(e.body,'$.operation.Process.ExitCode')<>0 THEN 'failed'
 ELSE '' END`

func historyOperations(column string, q tool.HistoryQuery, args *[]any) string {
	if len(q.Operations) == 0 {
		return ""
	}
	for _, name := range q.Operations {
		*args = append(*args, name)
	}
	return " OR " + column + " IN (" + placeholders(len(q.Operations)) + ")"
}

// ListToolOutputs reads newest first. No raw argument, request text or private reasoning
// is part of the query. Truncation is applied after redaction in the runner.
func (s *Store) ListToolOutputs(ctx context.Context, session string, q tool.HistoryQuery, before int64) (tool.HistoryPage, error) {
	var page tool.HistoryPage
	if session != s.session.ID {
		return page, history.ErrNotFound
	}
	if before == 0 {
		before = math.MaxInt64
	}
	const count = 32
	if q.Author != "" {
		return page, nil
	} // Private journals have no author field.
	const name = "json_extract(body,'$.call.name')"
	const target = "coalesce(json_extract(display_args,'$.path'),json_extract(body,'$.skill.id'),'')"
	query := `SELECT sequence,` + name + "," + target + "," + historyStatus + `
 FROM tool_events e WHERE kind IN ('tool_succeeded','tool_failed','tool_interrupted','command_finished') AND ` + readableHistory + ` AND sequence<?`
	args := []any{before}
	if q.Text != "" {
		term := strings.ToLower(q.Text)
		args = append(args, term, term)
		query += " AND (instr(lower(" + name + "),?) OR instr(lower(" + target + "),?)" + historyOperations(name, q, &args) + ")"
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY sequence DESC LIMIT ?", append(args, count+1)...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	page.Items = make([]tool.HistoryItem, 0, count)
	for rows.Next() {
		if len(page.Items) == count {
			page.Next = page.Items[count-1].Ref
			break
		}
		var item tool.HistoryItem
		var seq int64
		if err := rows.Scan(&seq, &item.Tool, &item.Target, &item.Status); err != nil {
			return page, err
		}
		item.Ref = strconv.FormatInt(seq, 10)
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}

// StreamToolOutput verifies the original once and rechecks blocks for matching continuations.
// A private tool reference cannot select a teammate, parent or another conversation.
func (s *Store) StreamToolOutput(ctx context.Context, session string, sequence int64, out tool.HistoryOutput, mask func() func(string, bool) string) (err error) {
	if session != s.session.ID || sequence < 1 || mask == nil {
		return history.ErrNotFound
	}
	position := out.Position()
	previous := *position
	*position = tool.HistoryPosition{}
	var size, raw int
	var status, detail, code, name string
	err = s.db.QueryRowContext(ctx, `SELECT length(body)+length(refs),raw_bytes,
 CASE WHEN kind IN ('tool_succeeded','command_finished') THEN '' ELSE `+historyStatus+` END,
 CASE WHEN kind IN ('tool_succeeded','command_finished') THEN '' ELSE coalesce(json_extract(body,'$.text'),'') END,
 coalesce(json_extract(body,'$.error_code'),''),json_extract(body,'$.call.name')
 FROM tool_events e WHERE sequence=? AND (`+readableHistory+` OR (e.kind='tool_succeeded' AND json_extract(body,'$.call.name')='codemode' AND json_type(body,'$.output') IS NOT NULL))`, sequence).Scan(&size, &raw, &status, &detail, &code, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return history.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "" {
		data, encodeErr := json.Marshal(struct {
			Status  string `json:"status"`
			Code    string `json:"code,omitempty"`
			Content string `json:"content"`
		}{status, code, detail})
		if encodeErr != nil {
			return encodeErr
		}
		return out.WriteJSON("", data)
	}
	if size > content.BlockThreshold {
		return history.ErrReadLimit
	}
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	ref := record.EventReference{Session: session, Sequence: sequence}
	if raw >= content.BlockThreshold {
		original, ok, err := s.OpenOriginal(ctx, history.OriginalSource{Tool: ref, Field: history.OriginalOutput}, lease.Resize)
		if err != nil {
			return err
		}
		if ok {
			defer func() { err = errors.Join(err, original.Close()) }()
			out.ResetText()
			if original.ReadAt == nil {
				return content.StreamVerifiedEvidence(ctx, out, original.Stream, mask)
			}
			r := content.EvidenceRange{ReadAt: original.ReadAt}
			if previous.Index == original.Index && previous.Mask != nil {
				r.Offset, r.Mask = previous.Offset, previous.Mask
			}
			if err := r.Project(ctx, out, original.Stream, mask); err != nil {
				return err
			}
			if r.Offset > 0 {
				*position = tool.HistoryPosition{Index: original.Index, Offset: r.Offset, Mask: r.Mask}
			}
			return nil
		}
	}
	// Reserve for the envelope and its one contiguous output, excluding unrelated fields.
	if err = lease.Resize(3*size + 2*min(raw, content.BlockThreshold)); err != nil {
		return err
	}
	body, err := s.ReadToolOutput(ctx, ref)
	if err != nil {
		return err
	}
	pump := func(_ context.Context, emit func([]byte) error) error { return emit(body) }
	if len(body) < content.BlockThreshold {
		err = out.WriteJSON(name, body)
		if !errors.Is(err, io.ErrShortBuffer) {
			return err
		}
	}
	out.ResetText()
	return content.StreamEvidence(ctx, out, pump, mask)
}
