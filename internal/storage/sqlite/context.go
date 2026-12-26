// Purpose: Load every uncompacted model message in chronological order without a newest-record cutoff.
// Pattern: Repository projection.
// Usage: The agent journal supplies a committed compaction timeline boundary and a byte budget.
// Related: internal/storage/sqlite/messages.go, internal/agent/run/context.go.
package sqlite

import (
	"bytes"
	"context"
	"math"
	"slices"

	json "github.com/goccy/go-json"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (s *Store) ContextMessages(ctx context.Context, session string, after int64, maxBytes int, images bool, reserve func(int) error) (messages []modelapi.Message, err error) {
	if err := s.checkSession(session); err != nil {
		return nil, err
	}
	if after < 0 || maxBytes < 1 {
		return nil, faults.Errorf(diagcatalog.SqliteInvalidConversationContextBounds)
	}
	overBudget := func() error {
		return &modelapi.ContextLimitError{Cause: faults.Errorf(diagcatalog.SqliteUncompactedConversationExceedsBytesNoMessagesWere, maxBytes)}
	}
	completed, err := s.lastCompletedDecision(ctx, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	total := 0
	for {
		page, err := s.decisionPage(ctx, completed, after, false)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return messages, nil
		}
		needed := total
		var selectedFields [decisionPageSize]map[string]bool
		var sizes []int
		if !images {
			selected := false
			for i, record := range page {
				selectedFields[i], err = textContextFields(record.body)
				if err != nil {
					return nil, err
				}
				selected = selected || selectedFields[i] != nil
			}
			if selected {
				sizes, err = s.contextReadSizes(ctx, page, selectedFields[:len(page)])
				if err != nil {
					return nil, err
				}
			}
		}
		for i, record := range page {
			size := record.size
			if sizes != nil {
				size = sizes[i]
			}
			if size > maxBytes-needed {
				return nil, overBudget()
			}
			needed += size
		}
		if reserve != nil {
			if err := reserve(needed); err != nil {
				return nil, err
			}
		}

		var shared map[string]string
		if s.room != nil {
			shared, err = s.sharedContext(ctx, page)
			if err != nil {
				return nil, err
			}
		}
		messages = slices.Grow(messages, len(page))
		for i, record := range page {
			fields := selectedFields[i]
			if fields == nil && record.size > maxBytes-total {
				return nil, overBudget()
			}
			// Reuse verified immutable text only within this admitted page.
			// Every logical occurrence still counts toward the context limit.
			if shared == nil && fields == nil && len(record.refs) > 2 {
				shared = make(map[string]string)
			}
			message, bodyBytes, err := s.contextRecord(ctx, record, fields, shared)
			if err != nil {
				return nil, err
			}
			message.TransientObservation = record.transientObservation
			message.ResultSequence = record.resultSequence
			size := record.size
			if fields != nil {
				message.Content += modelapi.ImageOmissionNotice
				size = bodyBytes + len(modelapi.ImageOmissionNotice)
			}
			total += size
			if total > maxBytes {
				return nil, overBudget()
			}
			if err := message.Check(); err != nil {
				return nil, err
			}
			messages = append(messages, message)
			after = record.sequence
		}
	}
}

func textContextFields(body []byte) (map[string]bool, error) {
	// The fast path does not parse ordinary text records a second time. A possible
	// key match is always confirmed structurally before any field is excluded.
	if !bytes.Contains(body, []byte(`"images"`)) {
		return nil, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	var pictures []struct{}
	if raw := root["images"]; raw != nil {
		if string(raw) == "null" {
			pictures = make([]struct{}, 1)
		} else {
			if err := json.Unmarshal(raw, &pictures); err != nil {
				return nil, err
			}
		}
	}
	if len(pictures) == 0 {
		return nil, nil
	}
	fields := make(map[string]bool, len(root)-1)
	for key := range root {
		if key != "images" {
			fields[key] = true
		}
	}
	return fields, nil
}
