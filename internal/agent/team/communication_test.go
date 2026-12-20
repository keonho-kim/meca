// Purpose: Propagate publication failures to the contributing peer.
// Pattern: Room-state transition regression tests.
// Usage: go test -race ./internal/agent/team -run TestContribution.
// Related: internal/agent/team/peer.go, internal/agent/team/publication.go, internal/tools/team/admission.go.
package team

import (
	"context"
	"errors"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
)

type rejectedSpeech struct {
	Repository
	err error
}

func (s rejectedSpeech) AppendTeamMessage(context.Context, channel.Message) (channel.Message, error) {
	return channel.Message{}, s.err
}

func TestContributionPublicationFailure(t *testing.T) {
	r := testRoom(t)
	want := errors.New("public speech could not be stored")
	r.options.Store = rejectedSpeech{Repository: r.options.Store, err: want}
	a := &Peer{ID: "Hana", room: r}
	if err := a.Emit(runrecord.Event{Kind: "progress", Text: "I will edit api/handler.go."}); !errors.Is(err, want) {
		t.Fatal(err)
	}
}
