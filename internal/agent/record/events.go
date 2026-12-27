// Purpose: Define durable execution events and atomic message/event journal entries.
// Pattern: Execution record value contracts.
// Usage: Runtime, SQLite and terminal projections exchange Event values.
// Related: internal/agent/run/journal.go, internal/storage/sqlite/events.go, internal/tui/transcript/events.go.
package record

import (
	"encoding/json"
	"io"
	"time"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/inference"
	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

const MaxChangePreviewBytes = 16 * 1024 * 1024

// CodeStats belongs to the journal, independent of the selected model result.
type CodeStats struct {
	Status       string `json:"status"`
	ReturnStatus string `json:"return_status,omitempty"`
	Calls        int    `json:"tool_calls"`
	Completed    int    `json:"completed_calls"`
}

type Event struct {
	Effect          *toolapi.Effect       `json:"effect,omitempty"`
	CodeStats       *CodeStats            `json:"code_stats,omitempty"`
	History         *toolapi.HistoryUsage `json:"history,omitempty"`
	PreparedCapture io.Closer             `json:"-"`
	Activity        *ModelActivity        `json:"-"`
	Presentation    string                `json:"presentation,omitempty"`
	// HistorySequence is a committed public timeline receipt, never persisted again.
	HistorySequence  int64                `json:"-"`
	Skill            *SkillRead           `json:"skill,omitempty"`
	OccurredAt       string               `json:"occurred_at,omitempty"`
	ErrorCode        string               `json:"error_code,omitempty"`
	Source           *source.Public       `json:"source,omitempty"`
	Team             *TeamNote            `json:"team,omitempty"`
	Agent            string               `json:"agent,omitempty"`
	Final            bool                 `json:"final,omitempty"`
	Reference        *EventReference      `json:"reference,omitempty"`
	Capture          json.RawMessage      `json:"capture,omitempty"`
	RunID            string               `json:"run_id,omitempty"`
	Generation       *Generation          `json:"generation,omitempty"`
	Statistics       *Statistics          `json:"statistics,omitempty"`
	ChangePreview    string               `json:"change_preview,omitempty"`
	MeasuredDuration time.Duration        `json:"-"`
	Usage            *modelapi.TokenUsage `json:"usage,omitempty"`
	Call             *toolapi.Call        `json:"call,omitempty"`
	Output           json.RawMessage      `json:"output,omitempty"`
	Operation        *toolapi.Operation   `json:"operation,omitempty"`
	Kind             string               `json:"kind"`
	Text             string               `json:"text"`
	Thinking         string               `json:"thinking,omitempty"`
	CallID           string               `json:"call_id,omitempty"`
	Checkpoint       *Checkpoint          `json:"checkpoint,omitempty"`
}

type Generation struct {
	Context           *modelapi.ContextMeasurement `json:"context,omitempty"`
	BeforeCompaction  *modelapi.ContextMeasurement `json:"before_compaction,omitempty"`
	FirstOutputMillis *int64                       `json:"first_output_millis,omitempty"`
	Speed             *OutputSpeed                 `json:"output_speed,omitempty"`
	ID                string                       `json:"id"`
	Role              inference.Role               `json:"role"`
	Attempt           int                          `json:"attempt"`
	ElapsedMillis     int64                        `json:"elapsed_millis"`
	MeasuredMillis    int64                        `json:"measured_millis,omitempty"`
}

// Entry belongs to one durability boundary; exactly one payload must be set.
type Entry struct {
	Board         *board.Post
	ChannelCursor int64
	Message       *modelapi.Message
	Event         *Event
	// Receipt, when provided for an event, receives its reference after commit.
	Receipt        *EventReference
	MessageReceipt *MessageReference
}

// MessageReference identifies a committed text original by its immutable timeline position.
type MessageReference struct {
	BoardPost int64 `json:"-"`
	Session   string
	Sequence  int64
}

// EventReference points to one committed original in the current or a private team session.
type EventReference struct {
	Shared   string `json:"-"`
	Session  string `json:"session"`
	Sequence int64  `json:"sequence"`
}
