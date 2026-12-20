// Purpose: Declare team request I/O factories and the live command-source registry.
// Pattern: Consumer-owned composition contracts.
// Usage: cmd/meca supplies concrete storage and local executors to Service.
// Related: internal/commands/teamrequest/request.go, internal/commands/teamrequest/peer.go.
package teamrequest

import (
	"context"
	"io"
	"sync"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	agentsession "github.com/keonho-kim/meca/internal/agent/session"
	"github.com/keonho-kim/meca/internal/agent/team"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/skills"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	teamtools "github.com/keonho-kim/meca/internal/tools/team"
)

type Store interface {
	agentsession.Store
	ContextCursor(context.Context, string) (int64, error)
}
type Child struct {
	Store   Store
	Session sessionstate.Session
	Close   func() error
}
type LocalOptions struct {
	Directory string
	Host      *host.Context
	Skills    *skills.Reader
	Images    chan struct{}
}
type Service struct {
	StreamReport func(context.Context, runrecord.MessageReference, io.Writer) error
	LoadSwarm    func() (prompt.Templates, error)
	Workspace    func() (*filesystem.Boundary, error)
	Spawn        func(context.Context, string, string) (Worker, error)
	assignments  []work.Assignment
	Repository   team.Repository
	Open         func(context.Context, string) (Child, error)
	NewTools     func(LocalOptions) (teamtools.Local, error)
	LoadPrompts  func() (prompt.Templates, error)
	Record       func(context.Context, runrecord.Event) error
	mu           sync.Mutex
	active       map[string]commandSource
}
