// Purpose: Preserve public collaboration references and self-reported work without copying message bodies.
// Pattern: Immutable event metadata.
// Usage: Team publication creates metadata; SQLite and terminal projections restore the same values.
// Related: internal/agent/record/events.go, internal/agent/channel/message.go.
package record

import (
	"slices"

	"github.com/keonho-kim/meca/internal/agent/team/source"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type TeamNote struct {
	Forward       int64     `json:"forward,omitempty"`
	ForwardAuthor string    `json:"forward_author,omitempty"`
	ReplyTo       int64     `json:"reply_to,omitempty"`
	ReplyAuthor   string    `json:"reply_author,omitempty"`
	Mentions      []string  `json:"mentions,omitempty"`
	BasedOn       int64     `json:"based_on,omitempty"`
	Work          *TeamWork `json:"work,omitempty"`
}

type TeamWork struct {
	Paths    []string            `json:"paths"`
	Contract string              `json:"contract,omitempty"`
	Revision uint64              `json:"revision,omitempty"`
	Domains  []source.WorkDomain `json:"domains,omitzero"`
}

// Clone transfers ownership at the public append boundary; readers share the frozen result.
// Recipients lists the reply author before other mentions. The actor and
// a repeated mention do not add another recipient to the public attribution.
func (n *TeamNote) Recipients(actor string) []string {
	if n == nil {
		return nil
	}
	var names []string
	if n.ReplyAuthor != "" && n.ReplyAuthor != actor {
		names = append(names, n.ReplyAuthor)
	}
	for _, name := range n.Mentions {
		if name != "" && name != actor && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func (n *TeamNote) Clone() *TeamNote {
	if n == nil {
		return nil
	}
	copy := *n
	copy.Mentions = slices.Clone(n.Mentions)
	slices.Sort(copy.Mentions)
	copy.Mentions = slices.Compact(copy.Mentions)
	if n.Work != nil {
		work := *n.Work
		work.Paths = slices.Clone(n.Work.Paths)
		work.Domains = slices.Clone(n.Work.Domains)
		copy.Work = &work
	}
	return &copy
}

func (n *TeamNote) Check(kind string) error {
	if n == nil {
		return nil
	}
	if kind != "team_discussion" && kind != "team_work" && kind != "team_progress" && kind != "team_message" {
		return faults.Errorf(diagcatalog.RecordCollaborationMetadataRequiresAPublicPeerEvent)
	}
	if n.Forward < 0 || (n.Forward == 0) != (n.ForwardAuthor == "") || n.Forward > 0 && kind != "team_discussion" {
		return faults.Errorf(diagcatalog.RecordInvalidPublicReplyReference)
	}
	if n.ReplyTo < 0 || n.BasedOn < 0 || (n.ReplyTo == 0) != (n.ReplyAuthor == "") {
		return faults.Errorf(diagcatalog.RecordInvalidPublicReplyReference)
	}
	if n.Work != nil && (kind != "team_work" || n.Work.Revision == 0) {
		return faults.Errorf(diagcatalog.RecordWorkMetadataRequiresAVersionedSelfDeclaration)
	}
	if n.Work != nil {
		if len(n.Work.Domains) > source.MaxWorkDomains {
			return faults.Errorf(diagcatalog.RecordWorkMetadataRequiresAVersionedSelfDeclaration)
		}
		for _, value := range n.Work.Domains {
			work, err := source.ParseWorkDomain(value)
			if err != nil || work != value {
				return faults.Errorf(diagcatalog.RecordWorkMetadataRequiresAVersionedSelfDeclaration)
			}
		}
	}
	return nil
}

const (
	TeamWorking  = "working"
	TeamComplete = "complete"
)

// TeamEnded releases transient output for a finished or interrupted worker.
// Older sessions use "left" without recording whether the work succeeded.
func (e *Event) TeamEnded() bool {
	return e != nil && e.Kind == "team_notice" && (e.Text == TeamComplete || e.Text == "left")
}
