// Purpose: Own project and host filesystem handles and captured-output cleanup for local tools.
// Pattern: Filesystem Adapter lifecycle.
// Usage: Composition root creates and closes Executor.
// Related: internal/tools/local/prepare.go, internal/tools/local/paths.go.
package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	"github.com/keonho-kim/meca/internal/tools/local/process"
)

type Executor struct {
	scoped                  bool
	mcp                     *mcp.Runtime
	browser                 *browser.Session
	arguments               argumentCache
	observed                fileObservations
	lastRead                atomic.Pointer[recentFile]
	skills                  *skills.Reader
	skillImageInput         atomic.Bool
	retained                artifactRetention
	imageReads              chan struct{}
	redactionVersion        func() int
	redactRange             func(string, int, int) (string, error)
	newChunkMask            func() func(string, bool) string
	liveOutputs             liveCaptures
	Files                   *fileview.Reader
	commands                process.Registry
	ownedServices           process.Services
	commandWait             time.Duration
	project, home           string
	artifacts               string
	artifactLease           *os.File
	projectRoot, systemRoot *os.Root
	redact                  func(string) string
	boundary                *filesystem.Boundary
}

type Options struct {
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
	if redact == nil {
		return nil, faults.Errorf(diagcatalog.HeadlessASecretRedactorIsRequired)
	}
	boundary, err := filesystem.New(project, home, private)
	if err != nil {
		return nil, err
	}
	project, home = boundary.Project(), boundary.Home()
	root, err := os.OpenRoot(project)
	if err != nil {
		return nil, err
	}
	system, err := os.OpenRoot(filepath.VolumeName(project) + string(filepath.Separator))
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	executor := &Executor{scoped: options.Scoped, mcp: options.MCP, imageReads: options.Images, project: project, home: home, projectRoot: root, systemRoot: system, redact: redact, boundary: boundary, commandWait: process.InitialWait}
	if executor.imageReads == nil {
		executor.imageReads = make(chan struct{}, 1)
	}
	executor.redactionVersion = options.RedactionVersion
	executor.newChunkMask = options.NewChunkMask
	executor.redactRange = options.RedactRange
	executor.skills = options.Skills
	if executor.skills == nil {
		executor.skills = skills.New(project, home, skills.Options{Redact: redact, Check: boundary.SkillTarget, RedactRange: options.RedactRange, Version: options.RedactionVersion})
	}
	executor.Files = fileview.NewGuarded(project, boundary.Check, func(scope policy.Scope, path string) (fileview.Target, error) {
		target, err := executor.resolveTarget(scope, path)
		return fileview.Target{Absolute: target.absolute, Relative: target.relative, Root: target.root}, err
	}, func(text string) string { return executor.redact(text) })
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
	executor.arguments.clear()
	executor.liveOutputs.releaseProjections()
	executor.commands.End()
	executor.liveOutputs.clear()
	err := errors.Join(observationErr, executor.projectRoot.Close(), executor.systemRoot.Close())
	if executor.artifacts != "" {
		err = errors.Join(err, os.RemoveAll(executor.artifacts))
	}
	executor.retained.clear()
	if executor.artifactLease != nil {
		err = errors.Join(err, executor.artifactLease.Close())
		executor.artifactLease = nil
	}
	return err
}
