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
		result, err := resultfmt.Encode(value, "Team invitation status")
		member, _ := value["member_name"].(string)
		kind := "invitePending"
		switch value["status"] {
		case "created", "restored":
			kind = "invited"
		case "already_working", "domain_active":
			kind = "alreadyWorking"
		case "capacity_full":
			kind = "inviteUnavailable"
		case "closing":
			kind = "inviteUnavailable"
		}
		result.Effect = &toolapi.Effect{Kind: kind, Target: member}
		return result, err
	case "list_team_members":
		page, err := e.Peer.Members(ctx, op.input.Cursor)
		if err != nil {
			return toolapi.Result{}, err
		}
		return resultfmt.Encode(page, "Team members")
	case "read_team_messages":
		var messages []channel.Message
		var next string
		var err error
		if op.input.Thread != 0 {
			messages, next, err = e.Peer.Thread(ctx, op.input.Thread, op.input.Cursor)
		} else {
			messages, next, err = e.Peer.Messages(ctx, op.input.Sequence, op.input.Index, op.input.Cursor)
		}
		if err != nil {
			return toolapi.Result{}, err
		}
		return messagePage(messages, next)
	case "discuss":
		var sequence int64
		var err error
		if op.input.Forward != 0 {
			sequence, err = e.Peer.Forward(ctx, op.input.Forward, op.input.ReplyTo, op.input.Mentions)
		} else {
			sequence, err = e.Peer.Discuss(ctx, op.input.Message, op.input.ReplyTo, op.input.Mentions)
		}
		if err != nil {
			return toolapi.Result{}, err
		}
		result, err := resultfmt.Encode(map[string]int64{"sequence": sequence}, "Published to the team")
		result.Source = &source.Public{Sequence: sequence, Author: e.Peer.ID, Kind: "team_discussion"}
		return result, err
	case "finish_work":
		if pending := e.pendingCommand(); pending != nil {
			return toolapi.Result{StartedKnown: true, Failed: true, Failure: pending}, pending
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
		if work.Sequence == 0 {
			result, err := resultfmt.Encode(map[string]any{"status": "unassigned", "changed": false}, "No active claim")
			result.Effect = &toolapi.Effect{Kind: "unchanged"}
			return result, err
		}
		result, err := resultfmt.Encode(map[string]any{"status": op.input.Finish, "changed": before != 0, "sequence": work.Sequence}, summary)
		if before != 0 {
			result.Effect = &toolapi.Effect{Kind: "released"}
		} else {
			result.Effect = &toolapi.Effect{Kind: "unchanged"}
		}
		return result, err
	case "wait":
		path := op.input.Path
		if path != "" {
			paths, err := e.canonicalPaths([]string{path}, false)
			if err != nil {
				return toolapi.Result{}, err
			}
			path = paths[0]
		}
		return waitResult(e.Peer.Wait(op.input.WorkRef, op.input.WaitMember, path, e.Local.ActiveCommand()))
	case "set_work":
		paths, err := e.canonicalPaths(op.input.Paths, true)
		if err != nil {
			return toolapi.Result{}, err
		}
		if len(op.input.DependsOn) > 0 || !e.Peer.HasWorkPaths(paths) {
			if pending := e.pendingCommand(); pending != nil {
				return toolapi.Result{StartedKnown: true, Failed: true, Failure: pending}, pending
			}
		}
		plan := agentteam.WorkPlan{Domains: op.input.Domains, DependsOn: op.input.DependsOn}
		work, err := e.Peer.SetWork(op.input.Summary, paths, op.input.Contract, op.input.ReplyTo, plan)
		if err != nil {
			if work.Member != "" {
				result, err := resultfmt.Encode(map[string]any{"status": "conflict", "next": "Keep your current work. Choose free paths or wait for the owner.", "owned": e.Peer.WorkPaths(), "owner": work.Member, "paths": work.Paths, "sequence": work.Sequence}, diagcatalog.Text(diagcatalog.TeamClaimHeld, work.Member, work.Sequence))
				result.Effect = &toolapi.Effect{Kind: "claimHeld", Target: work.Member}
				return result, err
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
			state, resume, err := e.Peer.WaitFor(plan.DependsOn)
			if err != nil || state != "ready" {
				return waitResult(agentteam.WaitTarget{Status: state, Sequence: work.Sequence}, resume, err)
			}
		}
		result.Effect = &toolapi.Effect{Kind: "claimed"}
		result.Source = &source.Public{Sequence: work.Sequence, Author: e.Peer.ID, Kind: "team_work"}
		return result, err

	}
	return toolapi.Result{}, faults.Errorf(diagcatalog.CatalogUnknownCooperativeTool)
}

func waitResult(response agentteam.WaitTarget, resume func(context.Context) (string, error), err error) (toolapi.Result, error) {
	if err != nil {
		return toolapi.Result{}, err
	}
	result, err := resultfmt.Encode(response, response.Status)
	if resume == nil {
		kind := "waitEnded"
		switch response.Status {
		case "blocked", "ambiguous", "unassigned":
			kind = "waitBlocked"
		}
		result.Effect = &toolapi.Effect{Kind: kind}
	} else {
		result.Effect = &toolapi.Effect{Kind: "teamWait"}
		result.Await = func(ctx context.Context) (json.RawMessage, *toolapi.Effect, error) {
			status, err := resume(ctx)
			if err != nil {
				return nil, nil, err
			}
			response.Status = status
			body, err := json.Marshal(response)
			return body, &toolapi.Effect{Kind: "waitEnded"}, err
		}
	}
	return result, err
}

// Project only public text and reply links. The journal retains attachments
// and private tracking fields without serializing them into a model result.
func messagePage(messages []channel.Message, next string) (toolapi.Result, error) {
	// Serialize the public shape directly so Code Mode can forward long
	// message bodies without decoding and re-encoding every nested field.
	type domain struct {
		Domain  string `json:"domain"`
		WorkRef int64  `json:"workRef,omitempty"`
	}
	type work struct {
		Paths    []string `json:"paths"`
		Contract string   `json:"contract,omitempty"`
		Domains  []domain `json:"domains,omitzero"`
	}
	type entry struct {
		Sequence      int64    `json:"sequence"`
		From          string   `json:"from"`
		Text          string   `json:"text"`
		Forward       int64    `json:"forward,omitempty"`
		ForwardAuthor string   `json:"forwardAuthor,omitempty"`
		ReplyTo       int64    `json:"replyTo,omitempty"`
		To            []string `json:"to,omitempty"`
		Final         bool     `json:"final,omitempty"`
		Work          *work    `json:"work,omitempty"`
	}
	items := make([]entry, len(messages))
	for i := range messages {
		e, m := &items[i], &messages[i]
		e.Sequence, e.From, e.Text, e.Final = m.Sequence, m.From, m.Text, m.Final
		if m.Note == nil {
			continue
		}
		e.ReplyTo, e.To = m.Note.ReplyTo, m.Note.Mentions
		e.Forward, e.ForwardAuthor = m.Note.Forward, m.Note.ForwardAuthor
		src := m.Note.Work
		if src == nil {
			continue
		}
		e.Work = &work{Paths: src.Paths, Contract: src.Contract}
		if src.Domains != nil {
			e.Work.Domains = make([]domain, len(src.Domains))
			for j, d := range src.Domains {
				e.Work.Domains[j] = domain{d.Domain, d.WorkRef}
			}
		}
	}
	return resultfmt.Encode(struct {
		Items []entry `json:"items"`
		Next  string  `json:"next_cursor,omitempty"`
	}{items, next}, "Team messages")
}
