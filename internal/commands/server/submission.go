// Purpose: Validate direct and attachment requests and recover durable retries before resolving uploads.
// Pattern: One admission boundary for both application input formats.
// Usage: All transports submit exactly one resolved request to admitTask.
// Related: internal/commands/server/tasks.go, internal/commands/server/identity.go.
package server

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/commands/input"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

// MaxPromptBytes limits accepted UTF-8 text independently of browser draft retention.
const MaxPromptBytes = 16 << 20

func (s *Service) Start(ctx context.Context, session, key, text string, images ...media.Image) (receipt.Task, error) {
	if !sessionstate.ValidID(session) {
		return receipt.Task{}, fault.New(diag.InvalidArgument, diag.ServerRequestSessionIsNotTheSelectedSession)
	}
	if !validRequestKey(key) {
		return receipt.Task{}, fault.New(diag.InvalidArgument, diag.ServerRequestKeyMustContainToUTFBytes)
	}
	if err := media.CheckInput(images); err != nil {
		return receipt.Task{}, err
	}
	request := input.Request{Text: text, Images: images, CompactOnly: commands.IsCompaction(text)}
	if err := checkPrompt(request, 0); err != nil {
		return receipt.Task{}, err
	}
	return s.submit(ctx, session, key, InputDigest(text, images), request, nil)
}

func (s *Service) StartAttachments(ctx context.Context, session, key, text string, ids, paths []string) (receipt.Task, error) {
	if !sessionstate.ValidID(session) || !validRequestKey(key) || len(ids) > media.MaxImages {
		return receipt.Task{}, fault.New(diag.InvalidArgument, diag.ServerRequestKeyMustContainToUTFBytes)
	}
	for _, id := range ids {
		if !strings.HasPrefix(id, "img_") || len(id) != 30 {
			return receipt.Task{}, fault.New(diag.InvalidArgument, diag.MediaAttachmentUnavailable)
		}
	}
	request := input.Request{Text: text, Paths: paths, CompactOnly: commands.IsCompaction(text)}
	if len(paths) > 256 || len(text) > MaxPromptBytes {
		return receipt.Task{}, fault.New(diag.InvalidArgument, diag.ServerPageInvalid)
	}
	if err := checkPrompt(request, len(ids)); err != nil {
		return receipt.Task{}, err
	}
	digest, err := attachmentDigest(ctx, text, ids, paths)
	if err != nil {
		return receipt.Task{}, err
	}
	return s.submit(ctx, session, key, digest, request, ids)
}

func checkPrompt(request input.Request, uploads int) error {
	attached := len(request.Images)+len(request.Paths)+uploads > 0
	if !utf8.ValidString(request.Text) || !attached && strings.TrimSpace(request.Text) == "" {
		return fault.New(diag.InvalidArgument, diag.ServerAUTFPromptIsRequired)
	}
	if attached && request.CompactOnly {
		return fault.New(diag.InvalidArgument, diag.ManualCompactionInput)
	}
	if request.Text != "" {
		return checkText(request.Text, MaxPromptBytes)
	}
	return nil
}

func (s *Service) submit(ctx context.Context, session, key string, identity [32]byte, request input.Request, ids []string) (receipt.Task, error) {
	ctx, done, err := s.beginOperation(ctx)
	if err != nil {
		return receipt.Task{}, err
	}
	defer done()
	// A retry can outlive its uploads and target files. Consult the ledger first.
	if task, found, err := s.existingRequest(ctx, session, key, identity); err != nil || found {
		return task, err
	}
	if len(ids) > 0 {
		request.Images, err = s.ImageAttachments(ids)
		if err != nil {
			return receipt.Task{}, err
		}
	}
	if len(request.Paths) > 0 {
		request.Text, err = s.resolvePaths(ctx, request.Text, request.Paths)
		if err != nil {
			return receipt.Task{}, err
		}
		request.Paths = nil
		if err := checkText(request.Text, MaxPromptBytes); err != nil {
			return receipt.Task{}, err
		}
	}
	return s.admitTask(ctx, session, key, identity, request)
}

func (s *Service) LookupRequest(ctx context.Context, session, key string) (receipt.Task, error) {
	if !sessionstate.ValidID(session) || !validRequestKey(key) {
		return receipt.Task{}, fault.New(diag.InvalidArgument, diag.ServerPageInvalid)
	}
	return s.TaskStatus(ctx, receipt.TaskID(session, key))
}
