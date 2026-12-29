// Purpose: Convert visible domain values into the versioned wire schema and mask secret strings.
// Pattern: Pure external projection.
// Usage: Command replies and all event transports call these conversions.
// Related: api/meca/v1/state.proto, api/meca/v1/events.proto.
package serverapi

import (
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/redaction"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

func task(value server.Task) *v1.Task {
	return &v1.Task{Id: value.ID, SessionId: value.Session, Status: value.Status, Error: value.Error, Code: value.Code, Persistence: value.Persistence, Outcome: value.Outcome, SessionSummary: value.SessionSummary, HistoryThrough: value.HistoryThrough}
}

func wireAssignments(rows []work.Assignment) []*v1.SwarmAssignment {
	if len(rows) == 0 {
		return nil
	}
	out := make([]*v1.SwarmAssignment, len(rows))
	for i, a := range rows {
		out[i] = &v1.SwarmAssignment{Id: a.ID, Slot: a.Slot, Revision: a.Revision, Mode: a.Mode, Status: a.Status, Time: a.Time, Title: a.Title, Phase: a.Phase, Tool: a.Tool, Progress: a.Progress, Updated: a.Updated, Attempt: a.Attempt, SourceTask: a.SourceTask, Author: a.Author, Notify: a.Notify,
			QueuedMs: a.QueuedMillis, LaunchedMs: a.LaunchedMillis, FinishedMs: a.FinishedMillis,
			Recipients: a.Recipients, ChangedFiles: a.ChangedFiles,
		}
	}
	return out
}

func snapshot(value server.Snapshot) *v1.Snapshot {
	value = server.BoundSnapshot(value)
	s := &v1.Snapshot{WorkspaceId: value.Workspace, Cursor: value.Cursor, Swarm: value.Swarm, SwarmConcurrency: int32(value.SwarmConcurrency), Team: value.Team, Session: wireSession(value.Session), Model: wireModel(value.Selection), Concurrency: int64(value.Concurrency), NextTask: value.NextTask, TotalTasks: int64(value.TotalTasks), Language: value.Language, ActivityTruncated: value.ActivityTruncated}
	s.Assignments = wireAssignments(value.Assignments)
	for _, t := range value.Tasks {
		s.Tasks = append(s.Tasks, task(t))
	}
	for _, x := range value.Executions {
		s.Executions = append(s.Executions, &v1.Execution{TaskId: x.Task, Session: wireSession(x.Session), Model: wireModel(x.Selection), Team: x.Team, Statistics: wireStatistics(x.Statistics), StartedAt: wireTime(x.StartedAt)})
	}
	if value.Task != nil {
		s.Task = task(*value.Task)
	}
	if x := value.Execution; x != nil {
		s.Execution = &v1.Execution{TaskId: x.Task, Session: wireSession(x.Session), Model: wireModel(x.Selection), Team: x.Team, Statistics: wireStatistics(x.Statistics), StartedAt: wireTime(x.StartedAt)}
	}

	for _, d := range value.Drafts {
		s.Drafts = append(s.Drafts, &v1.Draft{Presentation: d.Presentation, StartSequence: d.StartSequence, HistorySequence: d.HistorySequence, TaskId: d.Task, Agent: d.Agent, Generation: d.Generation, Text: d.Text, Thinking: d.Thinking, Truncated: d.Truncated, TextBytes: d.TextBytes, ThinkingBytes: d.ThinkingBytes, Committed: d.Committed})
	}
	for _, e := range value.Activity {
		s.Activity = append(s.Activity, event(e))
	}
	return s
}

func wireSession(value sessionstate.Session) *v1.Session {
	if value.ID == "" {
		return nil
	}
	return &v1.Session{Id: value.ID, ProjectRoot: value.ProjectRoot, DisplayRoot: value.DisplayRoot}
}

func wireModel(m connection.Selection) *v1.Model {
	if m.Model == "" {
		return nil
	}
	details := m.Details
	if details == nil {
		details = &connection.ModelInfo{ID: m.Model}
	}
	reasoning := connection.ReasoningOptions(m.Connection.Kind, details)
	value := &v1.Model{
		ReasoningLevels: reasoning.Levels, ReasoningOff: reasoning.Off, Provider: string(m.Connection.Kind),
		Endpoint: m.Connection.Endpoint, Model: m.Model, CredentialSaved: m.Connection.CredentialRef != "",
		Thinking: m.Thinking, ThinkingSupported: m.ThinkingSupported,
	}
	if ref := m.External; ref != nil {
		value.External = &v1.HostReference{App: ref.App, Ref: ref.Ref, Version: ref.Version}
	}
	if m.ReasoningEffort != nil {
		value.ReasoningEffort = new(*m.ReasoningEffort)
	}
	value.ContextWindow = int32(m.ContextWindow())
	if m.Details != nil {
		value.Notice = m.Details.Notice
		value.ImageInputState, value.ImageInputSupported = m.Details.ImageInput.State, m.Details.ImageInput.Supported()
	}
	return value
}

func event(value server.Event) *v1.Event {
	e := value.Record
	result := &v1.Event{MutationKey: value.MutationKey, WorkspaceId: value.Workspace, Cursor: value.Cursor, SessionId: value.Session, TaskId: value.Task, Agent: e.Agent, RunId: e.RunID, Generation: value.Generation, Kind: e.Kind, Reset_: value.Reset, Truncated: value.Truncated, Final: e.Final}
	if p := value.Preferences; p != nil {
		result.Preferences = &v1.ExecutionPreferences{Team: *p.Team, Swarm: *p.Swarm}
		if p.SwarmConcurrency != nil {
			result.Preferences.SwarmConcurrency = *p.SwarmConcurrency
		}
	}
	if a := value.Assignments; a != nil {
		result.AssignmentUpdate = &v1.AssignmentUpdate{Replace: a.Replace, Rows: wireAssignments(a.Rows)}
	}
	if value.Outcome != nil {
		result.Outcome = &v1.RunOutcome{Status: string(value.Outcome.Status), Reason: value.Outcome.Reason}
	}
	result.Status, result.Error = value.Status, value.Error
	result.Sequence = value.Sequence
	result.MeasuredMillis = e.MeasuredDuration.Milliseconds()
	result.OccurredAt, result.ErrorCode = e.OccurredAt, e.ErrorCode

	result.Usage = wireUsage(e.Usage)
	if e.Statistics != nil {
		result.Statistics = wireStatistics(*e.Statistics)
	}
	if e.Generation != nil {
		g := e.Generation
		result.Measurement = &v1.GenerationMeasurement{Id: g.ID, Role: string(g.Role), Attempt: int32(g.Attempt), ElapsedMillis: g.ElapsedMillis, MeasuredMillis: g.MeasuredMillis}
	}
	result.Presentation = e.Presentation
	result.HistorySequence = e.HistorySequence
	result.HistoryThrough = value.HistoryThrough
	eventContent(result, value)
	return result
}

func textPreview(text string) string {
	const limit = 16 << 10
	if len(text) <= limit {
		return text
	}
	n := limit
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}

func (a *API) sanitize(value proto.Message) {
	if a.Redact == nil {
		return
	}
	var visit func(protoreflect.Message, bool)
	visit = func(m protoreflect.Message, inherited bool) {
		clipped := inherited
		if field := m.Descriptor().Fields().ByName("truncated"); field != nil {
			clipped = clipped || m.Get(field).Bool()
		}
		m.Range(func(f protoreflect.FieldDescriptor, v protoreflect.Value) bool {
			if f.IsList() {
				list := v.List()
				for i := 0; i < list.Len(); i++ {
					if f.Kind() == protoreflect.MessageKind {
						visit(list.Get(i).Message(), clipped)
					} else if f.Kind() == protoreflect.StringKind {
						list.Set(i, protoreflect.ValueOfString(a.Redact(list.Get(i).String())))
					}
				}
			} else if f.Kind() == protoreflect.MessageKind {
				visit(v.Message(), clipped)
			} else if f.Kind() == protoreflect.StringKind {
				redact := a.Redact
				if clipped && a.RedactPreview != nil && (f.Name() == "text" || f.Name() == "thinking" || f.Name() == "preview" || f.Name() == "diff" || f.Name() == "summary" || f.Name() == "contract") {
					redact = a.RedactPreview
				}
				m.Set(f, protoreflect.ValueOfString(redact(v.String())))
			} else if f.Kind() == protoreflect.BytesKind && f.Name() == "arguments_json" {
				body, err := redaction.RedactJSON(v.Bytes(), a.Redact)
				if err != nil {
					m.Clear(f)
				} else {
					m.Set(f, protoreflect.ValueOfBytes(body))
				}
			}
			return true
		})
	}
	visit(value.ProtoReflect(), false)
}

func notificationCursor(n *v1.Notification) string {
	if s := n.GetSnapshot(); s != nil {
		return s.Cursor
	}
	if e := n.GetEvent(); e != nil {
		return e.Cursor
	}
	return ""
}

func validCorrelation(id string) bool {
	return len(id) > 0 && len(id) <= 128 && !strings.ContainsAny(id, "\r\n\x00")
}
