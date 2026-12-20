// Purpose: Execute team lifecycle, work and public-conversation operations through the owning peer.
// Pattern: One-shot collaboration operation.
// Usage: The run owner validates and commits these outcomes before session termination.
// Related: internal/tools/team/catalog/catalog.go, internal/agent/team/membership.go.
package team

import (
	"context"
	"encoding/json"
	"sync/atomic"

	"github.com/keonho-kim/meca/internal/agent/channel"
	agentteam "github.com/keonho-kim/meca/internal/agent/team"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	"github.com/keonho-kim/meca/internal/tools/team/catalog"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	resultfmt "github.com/keonho-kim/meca/internal/tools/result"
)

type coordinationOperation struct {
	executor *Executor
	call     toolapi.Call
	input    catalog.Arguments
	used     atomic.Bool
}

func (op *coordinationOperation) Preparation() toolapi.Preparation {
	return toolapi.Preparation{Name: op.call.Name, Target: op.input.Member}
}
func (op *coordinationOperation) Execute(ctx context.Context) (toolapi.Result, error) {
	if err := ctx.Err(); err != nil {
		return toolapi.Result{}, err
	}
	if !op.used.CompareAndSwap(false, true) {
		return toolapi.Result{}, faults.Errorf(diagcatalog.TeamOperationAlreadyExecuted)
	}
	e := op.executor
	switch op.call.Name {
	case "add_team_member":
		value, err := e.Peer.AddMember(ctx, agentteam.Invitation{Member: op.input.Member, Domain: op.input.Domain, Message: op.input.Message, WorkRef: op.input.WorkRef})
		if err != nil {
			return toolapi.Result{}, err
		}
		return resultfmt.Encode(value, "Team invitation status")
	case "list_team_members":
		page, err := e.Peer.Members(ctx, op.input.Cursor)
		if err != nil {
			return toolapi.Result{}, err
		}
		return resultfmt.Encode(page, "Team members")
	case "read_team_messages":
		messages, next, err := e.Peer.ReadMessages(ctx, op.input.After)
		if err != nil {
			return toolapi.Result{}, err
		}
		// Omit private versions without mutating shared history.
		for i, m := range messages {
			messages[i].Presentation, messages[i].Passive = "", false
			if m.Note != nil && m.Note.Work != nil {
				note, work := *m.Note, *m.Note.Work
				work.Revision = 0
				note.Work = &work
				messages[i].Note = &note
			}
		}
		return resultfmt.Encode(struct {
			Items []channel.Message `json:"items"`
			Next  string            `json:"next_cursor"`
		}{messages, next}, "Public conversation")
	case "discuss":
		sequence, err := e.Peer.Discuss(ctx, op.input.Message, op.input.ReplyTo, op.input.Mentions)
		if err != nil {
			return toolapi.Result{}, err
		}
		result, err := resultfmt.Encode(map[string]int64{"sequence": sequence}, "Published to the team")
		result.Source = &source.Public{Sequence: sequence, Author: e.Peer.ID, Kind: "team_discussion"}
		return result, err
	case "finish_work":
		if e.Local.ActiveCommand() != "" {
			return toolapi.Result{}, faults.Errorf(diagcatalog.TeamWaitRunning)
		}
		summary := op.input.Summary
		if summary == "" {
			summary = "Work " + op.input.Finish
		}
		before := e.Peer.WorkSequence()
		work, err := e.Peer.SetWork(summary, nil, "", 0, agentteam.WorkPlan{Finish: op.input.Finish})
		if err != nil {
			return toolapi.Result{}, err
		}
		return resultfmt.Encode(map[string]any{"status": op.input.Finish, "changed": before != 0, "sequence": work.Sequence}, summary)
	case "wait":
		if e.Local.ActiveCommand() != "" {
			return toolapi.Result{}, faults.Errorf(diagcatalog.TeamWaitRunning)
		}
		path := op.input.Path
		if path != "" {
			paths, err := e.canonicalPaths([]string{path}, false)
			if err != nil {
				return toolapi.Result{}, err
			}
			path = paths[0]
		}
		target := e.Peer.WaitTarget(op.input.WorkRef, op.input.WaitMember, path)
		if target.Status != "" {
			return resultfmt.Encode(target, target.Status)
		}
		return op.wait([]int64{target.Sequence}, target.Sequence)
	case "set_work":
		paths, err := e.canonicalPaths(op.input.Paths, true)
		if err != nil {
			return toolapi.Result{}, err
		}
		if len(op.input.DependsOn) > 0 || !e.Peer.HasWorkPaths(paths) {
			if e.Local.ActiveCommand() != "" {
				return toolapi.Result{}, faults.Errorf(diagcatalog.TeamSettleYourActiveCommandsBeforeChangingOr)
			}
		}
		plan := agentteam.WorkPlan{Domains: op.input.Domains, DependsOn: op.input.DependsOn}
		work, err := e.Peer.SetWork(op.input.Summary, paths, op.input.Contract, op.input.ReplyTo, plan)
		if err != nil {
			if work.Member != "" {
				return resultfmt.Encode(map[string]any{"status": "conflict", "next": "Keep your current work. Choose free paths or wait for the owner.", "owned": e.Peer.WorkPaths(), "owner": work.Member, "paths": work.Paths, "sequence": work.Sequence}, diagcatalog.Text(diagcatalog.TeamClaimHeld, work.Member, work.Sequence))
			}
			return toolapi.Result{}, err
		}
		result, err := resultfmt.Encode(struct {
			Status   string              `json:"status"`
			Member   string              `json:"member_name"`
			Paths    []string            `json:"paths"`
			Sequence int64               `json:"sequence"`
			Domains  []source.WorkDomain `json:"domains,omitzero"`
		}{"acquired", work.Member, work.Paths, work.Sequence, work.Domains}, "Team contribution updated")
		if err == nil && len(plan.DependsOn) > 0 {
			wait, waitErr := op.wait(plan.DependsOn, work.Sequence)
			if waitErr != nil || wait.Await != nil || wait.Summary != "ready" {
				return wait, waitErr
			}
		}
		result.Source = &source.Public{Sequence: work.Sequence, Author: e.Peer.ID, Kind: "team_work"}
		return result, err
	case "leave_team":
		if e.Local.ActiveCommand() != "" {
			return toolapi.Result{}, faults.Errorf(diagcatalog.TeamSettleActiveCommandsWithWaitCommandOr)
		}
		depart, err := e.Peer.Leave(ctx, op.input.Message)
		if err != nil {
			return toolapi.Result{}, err
		}
		status, next := "closed", "Your session is closing; its history remains available."
		if !depart {
			status = "report_required"
			next = "Answer the user directly with the combined results, checks and gaps. No further exit call is needed."
		}
		result, err := resultfmt.Encode(map[string]string{"status": status, "next": next}, "Contribution delivered")
		result.Depart = depart
		return result, err
	}
	return toolapi.Result{}, faults.Errorf(diagcatalog.CatalogUnknownCooperativeTool)
}

func (op *coordinationOperation) wait(refs []int64, sequence int64) (toolapi.Result, error) {
	state, resume, err := op.executor.Peer.WaitFor(refs)
	if err != nil {
		return toolapi.Result{}, err
	}
	response := struct {
		Status   string `json:"status"`
		Sequence int64  `json:"sequence"`
	}{state, sequence}
	result, err := resultfmt.Encode(response, state)
	if resume != nil {
		result.Await = func(ctx context.Context) (json.RawMessage, error) {
			status, err := resume(ctx)
			if err != nil {
				return nil, err
			}
			response.Status = status
			return json.Marshal(response)
		}
	}
	return result, err
}
