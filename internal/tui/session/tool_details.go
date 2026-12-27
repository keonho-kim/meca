// Purpose: Load one visible expanded tool result at a time and release detail bodies on collapse.
// Pattern: Owned cancellable read worker with event-loop result admission.
// Usage: Chat rendering requests a missing detail; notices apply only to the same source and language revision.
// Related: internal/tui/viewport/details.go, internal/storage/sqlite/tool_detail.go.
package session

import (
	"context"
	"errors"

	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/history"
	"github.com/keonho-kim/meca/internal/tui/transcript"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

type detailRead struct {
	cancel    context.CancelFunc
	abandoned bool
	layout    *viewport.LayoutRequest
}
type detailResult struct {
	memory          *processmemory.PayloadLease
	id, revision    int
	reference       runrecord.EventReference
	block           viewport.Block
	layout          *viewport.PreparedLayout
	err             error
	document        *originalDocument
	page, redaction int
}

const terminalDetailReadBytes = 1 << 20
const terminalDetailDisplayBytes = 16 << 20

func (r *detailResult) close() {
	if r == nil {
		return
	}
	if r.memory != nil {
		r.memory.Close()
		r.memory = nil
	}
	if r.document != nil {
		_ = r.document.document.Close()
		r.document = nil
	}
	r.block, r.layout = viewport.Block{}, nil
}

func (a *app) loadToolDetail(layout *viewport.Transcript) {
	if read := a.chat.details; read.cancel != nil {
		if read.layout != nil && !read.layout.Matches(layout.PendingLayout()) {
			a.cancelToolDetail()
		}
		return
	}
	if request := layout.PendingLayout(); request != nil {
		a.loadDetailLayout(*request)
		return
	}
	if !a.chat.output.HasOpenTools() || a.focus().page() != "chat" {
		return
	}
	id, ref := layout.PendingDetail()
	if ref == nil {
		return
	}
	store, ok := a.opts.Store.(interface {
		ToolEvent(context.Context, runrecord.EventReference, history.ReadBounds) (runrecord.Event, error)
	})
	if !ok {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.chat.details = detailRead{cancel: cancel}
	result := detailResult{id: id, revision: a.chat.historyRevision, reference: *ref}
	result.redaction = a.opts.Vault.RedactionVersion()
	for _, block := range a.chat.output.Blocks {
		if block.ID == id {
			result.page = block.DetailPage
			break
		}
	}
	if cached := a.chat.original; cached != nil {
		a.chat.original = nil
		if cached.reference == *ref && cached.redaction == result.redaction {
			result.document = cached
		} else {
			a.fail(cached.document.Close())
		}
	}
	language, redact := a.language, a.opts.Vault.Redact
	originalReader, _ := a.opts.Store.(history.OriginalReader)
	newMask := a.opts.Vault.NewChunkMask
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer cancel()
		result.memory = processmemory.NewPayloadLease()
		reserve := func(bytes int) error {
			return result.memory.Resize(4*max(terminalDetailReadBytes, bytes) + terminalDetailDisplayBytes)
		}
		err := reserve(0)
		var event runrecord.Event
		if err == nil && result.document == nil {
			event, err = store.ToolEvent(ctx, result.reference, history.ReadBounds{MaxBytes: terminalDetailReadBytes, Reserve: reserve})
		}
		paged := result.document != nil
		if errors.Is(err, history.ErrReadLimit) || err == nil && paged {
			if originalReader != nil {
				result.document, result.block, err = readOriginalPage(ctx, originalReader, result.reference, result.document, result.page, result.redaction, language, newMask, reserve)
				paged = err == nil && result.document != nil
			}
		}
		if err == nil {
			err = ctx.Err()
		}
		result.err = err
		if err == nil && !paged {
			event.Reference = nil
			event.Agent = ""
			blocks := (transcript.Formatter{Language: language, Redact: redact}).Event(event)
			if len(blocks) > 0 {
				result.block = blocks[0]
				if len(result.block.Text) > terminalDetailDisplayBytes {
					result.err, result.block = history.ErrReadLimit, viewport.Block{}
				}
			}
		}
		if err := ctx.Err(); err != nil {
			result.err, result.block = err, viewport.Block{}
		}
		if a.post(a.ctx, notice{Detail: &result}) != nil {
			result.close()
		}
	}()
}
func (a *app) receiveToolDetail(result *detailResult) {
	defer result.close()
	read := a.chat.details
	a.chat.details = detailRead{}
	if read.cancel == nil || read.abandoned || result.revision != a.chat.historyRevision {
		return
	}
	if result.layout != nil {
		if result.err == nil {
			a.chat.chatProjection.layout.ApplyLayout(*result.layout)
		} else {
			if read.layout != nil {
				a.chat.chatProjection.layout.FailLayout(*read.layout, a.language.Text("Failed: ")+a.opts.Vault.Redact(result.err.Error()))
			}
			a.fail(result.err)
		}
		return
	}
	if !a.chat.output.HasOpenTools() || a.focus().page() != "chat" {
		return
	}
	if result.document != nil && result.redaction != a.opts.Vault.RedactionVersion() {
		return
	}
	if result.err != nil {
		result.block.Text = "\n  " + a.language.Text("Failed: ") + a.opts.Vault.Redact(result.err.Error()) + "\n"
	}
	if a.chat.output.UpdateDetails(result.id, result.reference, result.block) && result.document != nil && result.document.document.Cached() {
		a.releaseOriginalDocument()
		a.chat.original, result.document = result.document, nil
	}
}

// Keep the slot until its worker responds so repeated toggles never overlap reads.
func (a *app) cancelToolDetail() {
	if read := &a.chat.details; read.cancel != nil && !read.abandoned {
		read.abandoned = true
		read.cancel()
	}
}
