// Purpose: Protect an individual change without publishing or replacing a contribution.
// Pattern: Transient reservation under the room's existing state lock.
// Usage: A peer holds this reservation from preparation through recording.
// Related: internal/agent/team/work.go, internal/tools/team/local.go.
package contribution

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// BeginWrite grants one short lease without changing the member's declared scope.
func (s *State) BeginWrite(member, path string, seen int64) error {
	for other, owner := range s.writers {
		if Overlaps(other, path) {
			return faults.Errorf(diagcatalog.ContributionOwnsAgreeOnAHandoffBeforeChanging, owner, other)
		}
	}
	if s.writers == nil {
		s.writers = make(map[string]string)
	}
	s.writers[path] = member
	if err := s.Check(member, []string{path}, seen); err != nil {
		delete(s.writers, path)
		return err
	}
	return nil
}

func (s *State) EndWrite(path string) { delete(s.writers, path) }
