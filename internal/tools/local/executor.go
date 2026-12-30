// Purpose: Own local execution resources, borrowing only shared workspace capabilities.
// Pattern: Filesystem Adapter lifecycle.
// Usage: Composition root creates and closes Executor.
// Related: internal/tools/local/prepare.go, internal/tools/local/paths.go.
package local

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"time"

	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/desktop"
	"github.com/keonho-kim/meca/internal/tools/local/process"
)

type Executor struct {
	desktop      atomic.Pointer[desktop.Session]
	desktopState string
	views        surface.Observer
	*FileAccess
	scoped           bool
	mcp              *mcp.Runtime
	browser          *browser.Session
	arguments        argumentCache
	observed         fileObservations
	lastRead         atomic.Pointer[recentFile]
	skills           *skills.Reader
	skillImageInput  atomic.Bool
	retained         artifactRetention
	imageReads       chan struct{}
	redactionVersion func() int
	redactRange      func(string, int, int) (string, error)
	newChunkMask     func() func(string, bool) string
	liveOutputs      liveCaptures

	commands      process.Registry
	ownedServices process.Services
	commandWait   time.Duration

	artifacts     string
	artifactLease *os.File
}

type Options struct {
	Views            surface.Observer
	EnableDesktop    bool
	Services         *process.Services
	Scoped           bool
	MCP              *mcp.Runtime
	Browser          *browser.Engine
	Skills           *skills.Reader
	Images           chan struct{}
	RedactRange      func(string, int, int) (string, error)
	RedactionVersion func() int
	NewChunkMask     func() func(string, bool) string
}

func NewExecutor(project, home, private string, redact func(string) string, options Options) (*Executor, error) {
	files, err := OpenFiles(project, home, private, redact)
	if err != nil {
		return nil, err
	}
	executor := &Executor{FileAccess: files, scoped: options.Scoped, mcp: options.MCP, imageReads: options.Images, commandWait: process.InitialWait}
	if executor.imageReads == nil {
		executor.imageReads = make(chan struct{}, 1)
	}
	executor.redactionVersion = options.RedactionVersion
	executor.newChunkMask = options.NewChunkMask
	executor.redactRange = options.RedactRange
	executor.skills = options.Skills
	if executor.skills == nil {
		executor.skills = files.SkillReader(options.RedactRange, options.RedactionVersion)
	}
	executor.commands.Save = executor.archiveCommand
	executor.commands.Services = options.Services
	if options.Services == nil {
		executor.commands.Services = &executor.ownedServices
	}
	executor.artifacts, executor.artifactLease, err = newArtifacts()
	if err != nil {
		return nil, errors.Join(err, executor.Close())
	}
	executor.browser = browser.New(private, executor.artifacts, redact, executor.redactionVersion, options.Browser)
	executor.browser.Observe(options.Views)
	if options.EnableDesktop {
		executor.desktopState, executor.views = private, options.Views
	}
	executor.commands.CaptureDirectory = executor.artifacts
	return executor, nil
}

// HasKeptCommands prevents idle eviction while a session owns a service.
func (executor *Executor) HasKeptCommands() bool { return executor.commands.Services.Active() }

// Services is shared only with workers belonging to this conversation.
func (executor *Executor) Services() *process.Services { return executor.commands.Services }

func (executor *Executor) Close() error {
	executor.ownedServices.Close()
	cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	observationErr := executor.EndObservations(cleanup)
	executor.StopCommands()
	err := errors.Join(observationErr, executor.FileAccess.Close())
	executor.retained.clear()
	if executor.artifactLease != nil {
		err = errors.Join(err, executor.artifactLease.Close())
		executor.artifactLease = nil
	}
	if executor.artifacts != "" {
		err = errors.Join(err, os.RemoveAll(executor.artifacts))
	}
	return err
}
