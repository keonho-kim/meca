// Purpose: Declare team-only native communication and history lookup tools.
// Pattern: Immutable tool catalog.
// Usage: The cooperative executor adds these definitions to the ordinary local tools.
// Related: internal/tools/team/executor.go, internal/tools/team/coordination.go.
package catalog

import (
	"slices"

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
	workRef := toolapi.Parameter{Name: "work_ref", Description: "Optional sequence of the public proposal from tools.team({action:\"discuss\", message}) for this exact work. Reuse it across invitations and declarations even if the labels differ.", Kind: toolapi.Integer, Min: 1, Max: source.MaxWorkRef}
	return []toolapi.Definition{
		{
			Name: "add_team_member",
			Description: "Invite one peer for uncovered work; omit workRef unless copying a tools.team({action:\"discuss\", message}) proposal number. " +
				"Review active teammates' current work, command progress and blockers in the team overview and public conversation. Include your own workload. " +
				"Offer the work to an active teammate who can start without delaying their other work. If a likely candidate's availability is unclear, ask them with tools.team({action:\"discuss\", message}) with to and wait for their reply before inviting. " +
				"Invite when no active teammate can take it now and your work can continue in parallel. " +
				"Omit name for a new named session or name an inactive teammate to restore their history. An active name returns status without assigning work or waking that peer. " +
				"Reuse an existing domain key or public workRef. If the work is already owned, an invitation is pending, or resources are unavailable, continue useful work within the active team.",
			Parameters: []toolapi.Parameter{
				domain, workRef,
				text("message", "Expected result, exact paths or inspection area, boundaries, ready prerequisites, relevant interfaces and why no active teammate can take it now.", true),
				text("member_name", "Optional inactive member's exact name from tools.team({action:\"members\"}).", false),
			},
		},
		{Name: "leave_team", Description: "Optional early handoff after settling commands. Use a plain answer for normal completion. If last, answer the user directly. Must be the final call.", Parameters: []toolapi.Parameter{text("message", "Your contribution, observed checks and remaining concerns.", true)}},
		{Name: "list_team_members", Description: "Page active and closed peers, work, paths and agreements omitted from the overview. Use a closed name with tools.team({action:\"invite\", domain, message}) to resume.", Parameters: cursor},
		{Name: "read_team_messages", Description: "Read public notes in order. Current updates arrive automatically.", Parameters: cursor},
		{
			Name:        "set_work",
			Description: "Reserve planned work or shell outputs. Success replaces your full declared scope. A conflict preserves it. Direct write and edit reserve their file automatically.",
			Parameters: []toolapi.Parameter{
				text("summary", "Your agreed responsibility or current result in the user's language, related to peers' actual work.", true),
				{Name: "paths", Description: "Exact file or directory paths. Use project-relative or absolute paths. Empty releases paths. No globs or whole project root.", Kind: toolapi.TextList, Required: true, AllowEmpty: true, Max: 64, MaxBytes: 4096},
				{Name: "domains", Description: "All work domains you currently own, including read-only work. Omit to retain current domains. An empty list releases them. Report completion separately.", Kind: toolapi.ObjectList, AllowEmpty: true, Max: source.MaxWorkDomains, Fields: []toolapi.Parameter{domain, workRef}},
				text("contract", "Optional shared interfaces, behavior and relevant agreed Spec reference.", false),
				{Name: "depends_on", Kind: toolapi.IntegerList, AllowEmpty: true, Max: 16, Description: "Only blocking inputs. Copy another peer’s current work # from the overview. Omit for independent work."},
				reply,
			},
		},
		{Name: "finish_work", Description: "Release early to continue other work, or signal a blocked handoff. When done, give a plain answer instead.", Parameters: []toolapi.Parameter{
			{Name: "status", Kind: toolapi.Text, Required: true, MaxBytes: 6, Values: []string{"ready", "failed"}, Description: "Use ready after producing the required input or failed if blocked."},
			text("summary", "Optional handoff details.", false),
		}},
		{Name: "wait", Description: "Wait alone on a peer input by path, member or work number. Pick exactly one. Pending work ends the script and resumes the model on readiness, failure or user input.", ArgumentType: `{path:string;member?:never;workRef?:never}|{member:string;path?:never;workRef?:never}|{workRef:number;member?:never;path?:never}`, Parameters: []toolapi.Parameter{
			{Name: "work_ref", Kind: toolapi.Integer, Min: 1, Max: source.MaxWorkRef, Description: "Work sequence from the overview."},
			{Name: "path", Kind: toolapi.LiteralPath, MaxBytes: 4096, Description: "Path owned by a teammate."},
			text("member", "Name of the producer.", false),
		}},
		{Name: "discuss", Description: "Share a decision, question, objection or evidence. Address peers with to or replyTo. The message is public and does not assign work or wait for replies.", Parameters: []toolapi.Parameter{text("message", "Your concise role/Spec proposal, acceptance, feedback, question or evidence in the user's language.", true), reply, {Name: "mentions", Description: "Optional exact names of other teammates whose attention is useful. Never include your own name. Omit unless particular other teammates need attention. The message remains public; inactive teammates are not restarted.", Kind: toolapi.TextList, AllowEmpty: true, Max: team.MaxMentions, MaxBytes: 4096}}},
	}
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
func Definitions() []toolapi.Definition {
	out := slices.Clone(catalog)
	for i := range out {
		out[i].Native = true
		out[i].ResultType = resultType(out[i].Name)
		switch out[i].Name {
		case "list_team_members":
			out[i].ResultDeclaration = memberTypes
		case "read_team_messages":
			out[i].ResultDeclaration = noteTypes
		}
		out[i].Parameters = slices.Clone(out[i].Parameters)
		for j := range out[i].Parameters {
			out[i].Parameters[j].Fields = slices.Clone(out[i].Parameters[j].Fields)
		}
	}
	return out
}
