// Purpose: Hold observed generation state shared by the wire format decoders.
// Pattern: Response-owned value state.
// Usage: The protocol reader owns one State and passes it to its selected decoder.
// Related: internal/provider/protocol/chunk.go, internal/provider/protocol/responses/stream.go.
package native

import (
	"errors"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

type State struct {
	Completion                    modelapi.Event
	Calls                         Calls
	Usage                         *modelapi.TokenUsage
	Finished, Streaming, Received bool
	Failure                       error
	Continuation                  []byte
}

func (s *State) EmitFailedUsage(err error, emit func(modelapi.Event) error) error {
	var limit *modelapi.OutputLimitError
	if s.Calls.Count() > 0 && errors.As(err, &limit) {
		copy := *limit
		copy.PartialTool = true
		err = &copy
	}
	if s.Usage != nil {
		return errors.Join(err, emit(modelapi.Event{Usage: s.Usage, Streaming: s.Streaming}))
	}
	return err
}

// ValidCounters checks individual reports before arithmetic or merging.
// A missing counter in a delta leaves the last value unchanged.
func ValidCounters(values ...*int64) bool {
	for _, v := range values {
		if v != nil && (*v < 0 || *v > modelapi.MaxCallTokens) {
			return false
		}
	}
	return true
}
