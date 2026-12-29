// Purpose: Declare server-owned session resources and transport-independent control values.
// Pattern: Consumer-owned I/O contracts.
// Usage: cmd/meca composes resources; serverapi invokes Service commands.
// Related: internal/commands/server/service.go, internal/commands/agentrequest/request.go.
package server

import (
	"context"
	"sync"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	conversationruntime "github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/modelchange"
	"github.com/keonho-kim/meca/internal/commands/teamrequest"
	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/storage/history"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type History interface {
	TimelineHead(context.Context, string) (int64, error)
	TimelineSummaries(context.Context, string, int64, int, history.ReadBounds) ([]history.Record, int64, error)
	ToolEvent(context.Context, record.EventReference, history.ReadBounds) (record.Event, error)
	SetExecutionMode(context.Context, work.Mode) error
}

// Conversation transfers its resources to Service only after Open succeeds.
type Conversation struct {
	Runtime       agentrequest.Runtime
	History       History
	Models        modelchange.SelectionStore
	Team          *teamrequest.Service
	Mode          work.Mode
	Close         func() error
	Model         *conversationruntime.Model
	InheritsModel bool
	readers       sync.WaitGroup
	readContext   context.Context
	stopReaders   context.CancelFunc
}

type ModelSettings struct {
	External                             *connection.ExternalRef
	Session                              string
	Provider, Endpoint, Name, Credential string
	Thinking                             *bool
	Effort                               *string
	Remember                             bool
	DefaultModel                         bool
}

type PreparedModel struct {
	Selection connection.Selection
	Generator model.Generator
	Close     func()
}

// Ledger commits admission before any model or tool work; duplicates never run again.
type Ledger interface {
	Admit(context.Context, string, string, [32]byte) (Task, bool, error)
	Get(context.Context, string) (Task, error)
	Finish(context.Context, Task) error
}

type Options struct {
	OnFinished       func(Task)
	MCP              *mcp.Runtime
	BindTools        func(context.Context, host.Context, agentrequest.Tools) (agentrequest.Tools, error)
	Attachments      *AttachmentPool
	WorkspaceID      string
	Feed             *Feed
	Capacity         *Capacity
	Effects          *workspacegate.Gate
	CurrentConfig    func() config.Config
	ModelCredentials modelchange.CredentialWriter
	Delete           func(context.Context, string) error
	Diagnose         func(context.Context, connection.Selection, string) (connection.Capabilities, error)
	Files            fileview.Source
	MutateEntry      func(context.Context, policy.Scope, fileview.EntryMutation) (string, error)
	Mutations        FileMutationLedger
	References       FileReferences
	Read             func(context.Context, string) (*Conversation, error)
	Usage            func(context.Context, string) (model.TokenUsage, error)
	UsageReport      func(context.Context, string) (model.UsageReport, error)
	Discover         func(context.Context, connection.Selection, string, setup.Defaults) ([]connection.ModelInfo, *connection.Selection, error)
	Concurrency      int
	Skills           *skills.Reader
	Config           config.Config
	Open             func(context.Context, string, bool, config.Config) (*Conversation, error)
	List             func(context.Context, string, int, bool) ([]sessionstate.Conversation, string, error)
	// Summaries reads task-page titles without opening conversation runtimes.
	Summaries func(context.Context, []string) (map[string]string, error)
	// PrepareModel reads metadata and returns an owned client without saving selections or credentials.
	PrepareModel func(context.Context, connection.Selection, string, setup.Defaults) (PreparedModel, error)
	UpdateConfig func(context.Context, func(*config.Config)) (config.Config, error)
	Ledger       Ledger
}

type Task struct {
	ID, Session, Status, Error, Code, Persistence, Outcome, SessionSummary string
	HistoryThrough                                                         int64
}

const (
	PersistencePending   = "pending"
	PersistenceConfirmed = "confirmed"
	PersistenceUncertain = "uncertain"
)

type Draft struct {
	Presentation             string
	StartSequence            uint64
	HistorySequence          int64
	TextBytes, ThinkingBytes int64
	Task                     string
	Agent                    string
	Generation               uint64
	Text, Thinking           string
	Truncated                bool
	Committed                bool
}
type ExecutionState struct {
	StartedAt  time.Time
	Statistics record.Statistics
	Task       string
	Session    sessionstate.Session
	Selection  connection.Selection
	Team       bool
}

type Snapshot struct {
	Workspace         string
	ActivityTruncated bool
	Swarm             bool
	SwarmConcurrency  int
	Assignments       []work.Assignment
	Activity          []Event
	Language          string
	NextTask          string
	TotalTasks        int
	Tasks             []Task
	Concurrency       int
	Executions        []ExecutionState
	Execution         *ExecutionState
	Cursor            string
	Session           sessionstate.Session
	Task              *Task
	Selection         connection.Selection
	Team              bool
	Drafts            []Draft
}
type Event struct {
	Preferences           *ExecutionSettings
	Assignments           *work.AssignmentUpdate
	HistoryThrough        int64
	ToolPhase             record.ToolPhase
	MutationKey           string
	Outcome               *work.End
	Workspace             string
	Sequence              uint64
	Cursor, Session, Task string
	Status, Error         string
	Generation            uint64
	Reset, Truncated      bool
	Record                record.Event
}
type Batch struct {
	Snapshot *Snapshot
	Events   []Event
}

func (s *Service) requireConversation() error {
	if s.closed || s.ctx.Err() != nil {
		return faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerIsShuttingDown)
	}
	if s.conversations.conversation == nil {
		return faults.New(diagcatalog.FailedPrecondition, diagcatalog.ServerOpenASessionFirst)
	}
	return nil
}
func (s *Service) requireAvailable() error {
	if s.closed || s.ctx.Err() != nil {
		return faults.New(diagcatalog.Unavailable, diagcatalog.ServerServerIsShuttingDown)
	}
	if s.completionErr != nil {
		return faults.New(diagcatalog.CompletionNotSaved, diagcatalog.CompletionUncertain)
	}
	if s.executionErr != nil {
		return faults.New(diagcatalog.Internal, diagcatalog.UnexpectedFailure)
	}
	if s.changing {
		return faults.New(diagcatalog.Conflict, diagcatalog.ServerSessionConfigurationIsChanging)
	}
	return nil
}
func checkText(value string, max int) error {
	if len(value) == 0 || len(value) > max {
		return faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerTextMustContainToBytes, max)
	}
	return nil
}
