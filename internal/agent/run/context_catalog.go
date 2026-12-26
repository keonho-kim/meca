// Purpose: Reserve generated tool descriptions and share one immutable team catalog per request.
// Pattern: Request-scoped cache with exact capability and schema matching.
// Usage: Startup and image capability changes refresh the active Code Mode definition.
// Related: internal/agent/run/context_memory.go, internal/commands/teamrequest/request.go, internal/tools/codemode/catalog.go.
package run

import (
	"reflect"
	"sync"

	tool "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

// SharedCatalog retains only the first team's immutable schema. Changed capabilities
// get a private description, including when a provider rejects image input.
type SharedCatalog struct {
	mu       sync.Mutex
	catalog  codemode.Catalog
	bindings *codemode.Bindings
	code     tool.Definition
}

func (s *execution) refreshCodeDefinition() error {
	if s.runner.Delegation != nil {
		// Parent capabilities are built from a live snapshot at decision time.
		return nil
	}
	catalog := codemode.Catalog{Shared: s.channelRole(), Tools: s.context.definitions}
	shared := s.runner.SharedCatalog
	if shared != nil {
		shared.mu.Lock()
		defer shared.mu.Unlock()
		if shared.code.Name != "" && reflect.DeepEqual(shared.catalog, catalog) {
			if err := s.reserveCatalog(int64(len(shared.code.Description))); err != nil {
				return err
			}
			s.context.codeDefinition = shared.code.Clone()
			s.context.bindings = shared.bindings
			return nil
		}
	}
	size := catalog.DefinitionBytes()
	if err := s.reserveCatalog(size); err != nil {
		return err
	}
	s.context.codeDefinition = catalog.SizedDefinition(size)
	s.context.bindings = catalog.Bind()
	if shared != nil && shared.code.Name == "" {
		shared.catalog, shared.bindings = catalog, s.context.bindings
		shared.code = s.context.codeDefinition.Clone()
	}
	return nil
}

func (s *execution) reserveCatalog(size int64) error {
	previous := s.context.catalogBytes
	s.context.catalogBytes = size
	if err := s.reserveContext(s.context.historyBytes); err != nil {
		s.context.catalogBytes = previous
		return err
	}
	return nil
}
