// Purpose: Declare team-only native communication and history lookup tools.
// Pattern: Immutable tool catalog.
// Usage: The cooperative executor adds these definitions to the ordinary local tools.
// Related: internal/tools/team/executor.go, internal/tools/team/coordination.go.
package catalog

import (
	"github.com/keonho-kim/meca/internal/agent/team"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

var catalog = buildDefinitions()

func buildDefinitions() []toolapi.Definition {
	text := func(name, description string, required bool) toolapi.Parameter {
		return toolapi.Parameter{Name: name, Description: description, Kind: toolapi.Text, Required: required, MaxBytes: 64 * 1024 * 1024}
	}
	cursor := []toolapi.Parameter{{Name: "cursor", Kind: toolapi.Text, MaxBytes: 64, Description: "Pass value.nextCursor from the same action to continue."}}
	reply := toolapi.Parameter{Name: "reply_to", Description: "Optional public sequence to reply to or follow up, including your earlier note. Links context, not permission or assignment.", Kind: toolapi.Integer, Min: 1, Max: 1<<53 - 1}
	domain := toolapi.Parameter{Name: "domain", Description: "Stable shared key for the independent work domain, such as api-compatibility. Reuse the same key for the same work.", Kind: toolapi.SingleLineText, Required: true, Max: source.MaxWorkDomainCharacters}
	workRef := toolapi.Parameter{Name: "work_ref", Description: "Optional sequence of the public proposal for this exact work. Reuse it across invitations and declarations even if the labels differ.", Kind: toolapi.Integer, Min: 1, Max: source.MaxWorkRef}
	defs := []toolapi.Definition{
		{
			Name: "add_team_member", Returns: invite,
			Detail: "Invite one peer for uncovered work. Omit name for a new session, or invite a peer marked complete by name to resume. Reuse known domains and workRef.",
			Parameters: []toolapi.Parameter{
				domain, workRef,
				text("message", "Expected result, exact paths or inspection area, boundaries, ready prerequisites, relevant interfaces and what remains uncovered.", true),
				text("member_name", "Returning peer's exact name from the roster.", false),
			},
		},
		{Name: "list_team_members", Returns: members,
			Detail: "List working and complete peers, their work and agreements. Invite a peer marked complete by name to resume.", Parameters: cursor},
		{Name: "read_team_messages", Returns: messages,
			Description:  "Unread by default. Use sequence, thread or index for older chat.",
			Detail:       "Open a message, a thread with replies or the room index.",
			ArgumentType: `{sequence:number;thread?:never;index?:never;cursor?:never}|{sequence?:never;cursor?:string}&({thread?:number;index?:never}|{thread?:never;index?:boolean})`,
			Parameters: []toolapi.Parameter{
				{Name: "sequence", Kind: toolapi.Integer, Min: 1, Max: 1<<53 - 1, Description: "One public message number."},
				{Name: "thread", Kind: toolapi.Integer, Min: 1, Max: 1<<53 - 1, Description: "Message number for a conversation with its replies."},
				{Name: "index", Kind: toolapi.Boolean, Description: "Look up older public message numbers without reading their text."},
				cursor[0],
			}},
		{
			Name: "set_work", Returns: claim,
			Description: "Edits reserve paths.",
			Detail:      "Reserve planned work or shell outputs. Success replaces your full declared scope. A conflict preserves it.",
			Parameters: []toolapi.Parameter{
				text("summary", "Your agreed responsibility or current result in the user's language, related to peers' actual work.", true),
				{Name: "paths", Description: "Exact file or directory paths. Use project-relative or absolute paths. Empty releases paths. No globs or whole project root.", Kind: toolapi.TextList, Required: true, AllowEmpty: true, Max: 64, MaxBytes: 4096},
				{Name: "domains", Item: &toolapi.ItemType{Name: "WorkDomain"}, Description: "All work domains you currently own, including read-only work. Omit to retain current domains. An empty list releases them. Report completion separately.", Kind: toolapi.ObjectList, AllowEmpty: true, Max: source.MaxWorkDomains, Fields: []toolapi.Parameter{domain, workRef}},
				text("contract", "Optional shared interfaces, behavior and relevant agreed Spec reference.", false),
				{Name: "depends_on", Kind: toolapi.IntegerList, AllowEmpty: true, Max: 16, Description: "Only blocking inputs. Copy another peer’s current work # from the overview. Omit for independent work."},
				reply,
			},
		},
		{Name: "finish_work", Returns: finish,
			Detail: "Release early to continue other work, or signal a blocked handoff. When done, give a plain answer instead.", Parameters: []toolapi.Parameter{
				{Name: "status", Kind: toolapi.Text, Required: true, MaxBytes: 6, Values: []string{"ready", "failed"}, Description: "Use ready after producing the required input or failed if blocked."},
				text("summary", "Optional handoff details.", false),
			}},
		{Name: "wait", Returns: wait,
			Description: "Wait for dependencies. A running command can block suspension.",
			Detail:      "Choose a path, member or work number. A pending wait ends the script until handoff, feedback or user input.", ArgumentType: `{path:string;member?:never;workRef?:never}|{member:string;path?:never;workRef?:never}|{workRef:number;member?:never;path?:never}`, Parameters: []toolapi.Parameter{
				{Name: "work_ref", Kind: toolapi.Integer, Min: 1, Max: source.MaxWorkRef, Description: "Work sequence from the overview."},
				{Name: "path", Kind: toolapi.LiteralPath, MaxBytes: 4096, Description: "Path owned by a teammate."},
				text("member", "Name of the producer.", false),
			}},
		{Name: "discuss", Returns: sequence.Result(),
			Description:  "Public chat. Mention with to or forward by sequence.",
			Detail:       "Send findings to peers. Use replyTo for replies.",
			ArgumentType: `{replyTo?:number}&({message:string;to?:string|string[];forward?:never}|{forward:number;to:string|string[];message?:never})`,
			Parameters: []toolapi.Parameter{
				text("message", "Share a finding, question or decision.", false),
				{Name: "forward", Kind: toolapi.Integer, Min: 1, Max: 1<<53 - 1, Description: "Public message number to forward."},
				{Name: "mentions", Description: "Mention teammates by exact name. Required for forwarding.", Kind: toolapi.TextList, AllowEmpty: true, Max: team.MaxMentions, MaxBytes: 4096},
				reply,
			}},
	}
	for i := range defs {
		defs[i].Native = true
	}
	return defs
}

// IsTool classifies the exact immutable native catalog without loading executors.
func IsTool(name string) bool { _, ok := definition(name); return ok }

func definition(name string) (toolapi.Definition, bool) {
	for _, item := range catalog {
		if item.Name == name {
			return item, true
		}
	}
	return toolapi.Definition{}, false
}

// Extend adds the peer contracts to request-owned definitions. External app
// names are not native capabilities, even when they match a local name.
func Extend(defs []toolapi.Definition) []toolapi.Definition {
	for i := range defs {
		d := &defs[i]
		if !d.Native {
			continue
		}
		switch d.Name {
		case "mcp":
			d.Description += " Team reads may set value.reused unless fresh:true."
		case "read_file":
			d.Returns = d.Returns.Or(pendingRead)
		}
	}
	return toolapi.AppendDefinitions(defs, catalog)
}
