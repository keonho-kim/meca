// Purpose: Protect an individual change without publishing or replacing a contribution.
// Pattern: Transient reservation under the room's existing state lock.
// Usage: A peer holds this reservation from preparation through recording.
// Related: internal/agent/team/work.go, internal/tools/team/local.go.
package contribution

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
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

// Check distinguishes missing ownership, conflicting work and unseen actual changes.
func (s *State) Check(member string, paths []string, seen int64) error {
	return s.check(member, paths, seen, false)
}

// CheckDirectory only authorizes creating missing path components. A peer can
// own a sibling file in the same directory without owning that directory.
func (s *State) CheckDirectory(member, path string, seen int64) error {
	return s.check(member, []string{path}, seen, true)
}

func (s *State) check(member string, paths []string, seen int64, mkdir bool) error {
	own := s.scopes[member]
	for _, path := range paths {
		conflicts := func(other string) bool {
			return platform.Contains(other, path) || !mkdir && platform.Contains(path, other)
		}
		for owner, scope := range s.scopes {
			for _, held := range scope.Paths {
				if owner != member && conflicts(held) {
					return faults.Errorf(diagcatalog.ContributionOwnsAgreeOnAHandoffBeforeChanging, owner, held)
				}
			}
		}
		covered := s.writers[path] == member
		for _, held := range own.Paths {
			if platform.Contains(held, path) || mkdir && platform.Contains(path, held) {
				covered = true
				break
			}
		}
		if !covered {
			return faults.Errorf(diagcatalog.ContributionIsOutsideYourCurrentContributionUseSet, path)
		}
		if s.latest <= seen {
			continue
		}
		if seen < s.discardedThrough {
			return faults.Errorf(diagcatalog.ContributionPathFactsNeedNewDecision)
		}
		for changed, fact := range s.changes {
			if fact.Member != member && fact.Sequence > seen && conflicts(changed) {
				return faults.Errorf(diagcatalog.ContributionChangedOrMayHaveAffectedAfterYour, fact.Member, changed)
			}
		}
	}
	return nil
}
