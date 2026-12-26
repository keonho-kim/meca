// Purpose: Project complete visible event content while keeping journal and execution-private fields off the wire.
// Pattern: Explicit public detail DTO mapping.
// Usage: document.go uses publicEvent for tool and saved-history originals without preview truncation.
// Related: internal/serverapi/detail/operation.go, internal/agent/record/events.go.
package detail

import (
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
)

type event struct {
	OccurredAt    string            `json:"occurredAt,omitempty"`
	ErrorCode     string            `json:"errorCode,omitempty"`
	Skill         *record.SkillRead `json:"skill,omitempty"`
	Kind          string            `json:"kind"`
	Agent         string            `json:"agent,omitempty"`
	Final         bool              `json:"final,omitempty"`
	RunID         string            `json:"runId,omitempty"`
	Text          string            `json:"text,omitempty"`
	Thinking      string            `json:"thinking,omitempty"`
	CallID        string            `json:"callId,omitempty"`
	ChangePreview string            `json:"changePreview,omitempty"`
	Call          *call             `json:"call,omitempty"`
	Output        json.RawMessage   `json:"output,omitempty"`
	Operation     *operation        `json:"operation,omitempty"`
	Reference     *reference        `json:"reference,omitempty"`
	Usage         *usage            `json:"usage,omitempty"`
	Statistics    *statistics       `json:"statistics,omitempty"`
	Team          *team             `json:"team,omitempty"`
}

type call struct {
	ExecutionID       string          `json:"executionId"`
	ParentExecutionID string          `json:"parentExecutionId,omitempty"`
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Arguments         json.RawMessage `json:"arguments"`
}
type reference struct {
	SessionID string `json:"sessionId"`
	Sequence  int64  `json:"sequence,string"`
}
type usage struct {
	InferenceCalls int64   `json:"inferenceCalls,string,omitempty"`
	InferenceUSD   float64 `json:"inferenceUsd,omitempty"`
	ChildCalls     int64   `json:"childCalls,string,omitempty"`
	ChildUSD       float64 `json:"childUsd,omitempty"`
	RetryCalls     int64   `json:"retryCalls,string,omitempty"`
	RetryUSD       float64 `json:"retryUsd,omitempty"`

	Reasoning      int64             `json:"reasoning,string,omitempty"`
	MeasuredInput  int64             `json:"measuredInput,string,omitempty"`
	MeasuredOutput int64             `json:"measuredOutput,string,omitempty"`
	SingleTokens   int64             `json:"singleTokens,string,omitempty"`
	TeamTokens     int64             `json:"teamTokens,string,omitempty"`
	SwarmTokens    int64             `json:"swarmTokens,string,omitempty"`
	CompactCalls   int64             `json:"compactCalls,string,omitempty"`
	InputUSD       float64           `json:"inputUsd,omitempty"`
	CacheUSD       float64           `json:"cacheUsd,omitempty"`
	OutputUSD      float64           `json:"outputUsd,omitempty"`
	CompactUSD     float64           `json:"compactUsd,omitempty"`
	Costs          []model.ModelCost `json:"costs,omitempty"`
	CostPartial    bool              `json:"costPartial,omitempty"`
	CacheRead      int64             `json:"cacheRead,string,omitempty"`
	CacheWrite     int64             `json:"cacheWrite,string,omitempty"`
	Input          int64             `json:"input,string"`
	Output         int64             `json:"output,string"`
	Cost           *float64          `json:"cost,omitempty"`
}
type statistics struct {
	ModelWaitMillis   int64    `json:"modelWaitMillis,string,omitempty"`
	PreparationMillis int64    `json:"preparationMillis,string,omitempty"`
	ActiveMillis      int64    `json:"activeMillis,string,omitempty"`
	FirstOutputMillis *int64   `json:"firstOutputMillis,string,omitempty"`
	TPS               *float64 `json:"tps,omitempty"`
	ThroughputTPS     *float64 `json:"throughputTps,omitempty"`
	CodeExecutions    int64    `json:"codeExecutions,string"`
	ToolExecutions    int64    `json:"toolExecutions,string"`
	Concurrent        bool     `json:"concurrent"`
	ElapsedMillis     int64    `json:"elapsedMillis,string"`
	GenerationMillis  int64    `json:"generationMillis,string"`
	Usage             *usage   `json:"usage,omitempty"`
}
type team struct {
	Forward       int64    `json:"forward,string,omitempty"`
	ForwardAuthor string   `json:"forwardAuthor,omitempty"`
	ReplyTo       int64    `json:"replyTo,string,omitempty"`
	ReplyAuthor   string   `json:"replyAuthor,omitempty"`
	Mentions      []string `json:"mentions,omitempty"`
	BasedOn       int64    `json:"basedOn,string,omitempty"`
	Paths         []string `json:"paths,omitempty"`
	Contract      string   `json:"contract,omitempty"`
	Revision      uint64   `json:"revision,string,omitempty"`
}

func publicUsage(value *model.TokenUsage) *usage {
	if value == nil {
		return nil
	}
	return &usage{
		InferenceCalls: value.Breakdown.InferenceCalls,
		InferenceUSD:   value.Breakdown.InferenceUSD,
		ChildCalls:     value.Breakdown.ChildCalls,
		ChildUSD:       value.Breakdown.ChildUSD,
		RetryCalls:     value.Breakdown.RetryCalls,
		RetryUSD:       value.Breakdown.RetryUSD,
		Reasoning:      value.Breakdown.Reasoning, MeasuredInput: value.Breakdown.MeasuredInput, MeasuredOutput: value.Breakdown.MeasuredOutput, SingleTokens: value.Breakdown.SingleTokens, TeamTokens: value.Breakdown.TeamTokens, SwarmTokens: value.Breakdown.SwarmTokens, CompactCalls: value.Breakdown.CompactCalls, InputUSD: value.Breakdown.InputUSD, CacheUSD: value.Breakdown.CacheUSD, OutputUSD: value.Breakdown.OutputUSD, CompactUSD: value.Breakdown.CompactUSD,
		Costs: value.Costs, Input: value.Input, Output: value.Output, Cost: value.Cost, CostPartial: value.CostPartial, CacheRead: value.CacheRead, CacheWrite: value.CacheWrite}
}

func publicEvent(value record.Event) *event {
	e := &event{Kind: value.Kind, Agent: value.Agent, Final: value.Final, RunID: value.RunID, Text: value.Text, Thinking: value.Thinking, CallID: value.CallID, ChangePreview: value.ChangePreview, Output: value.Output, Usage: publicUsage(value.Usage)}
	e.Kind, e.OccurredAt, e.ErrorCode, e.Skill = value.PublicKind(), value.OccurredAt, value.ErrorCode, value.Skill
	if value.Call != nil {
		e.Call = &call{ExecutionID: value.Call.ExecutionID, ParentExecutionID: value.Call.ParentExecutionID, ID: value.Call.ID, Name: value.Call.Name, Arguments: value.Call.Arguments}
	}
	if value.Reference != nil {
		e.Reference = &reference{value.Reference.Session, value.Reference.Sequence}
	}
	if value.Operation != nil {
		e.Operation = publicOperation(*value.Operation)
	}
	if s := value.Statistics; s != nil {
		e.Statistics = &statistics{ModelWaitMillis: s.ModelWaitMillis, PreparationMillis: s.PreparationMillis, TPS: s.TPS, ThroughputTPS: s.ThroughputTPS, ActiveMillis: s.ActiveMillis, FirstOutputMillis: s.FirstOutputMillis, CodeExecutions: s.CodeExecutions, ToolExecutions: s.ToolExecutions, Concurrent: s.Concurrent, ElapsedMillis: s.ElapsedMillis, GenerationMillis: s.GenerationMillis, Usage: publicUsage(s.Usage)}
	}
	if t := value.Team; t != nil {
		e.Team = &team{Forward: t.Forward, ForwardAuthor: t.ForwardAuthor, ReplyTo: t.ReplyTo, ReplyAuthor: t.ReplyAuthor, Mentions: t.Mentions, BasedOn: t.BasedOn}
		if t.Work != nil {
			e.Team.Paths, e.Team.Contract, e.Team.Revision = t.Work.Paths, t.Work.Contract, t.Work.Revision
		}
	}
	return e
}
