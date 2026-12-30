// Purpose: Page masked large terminal originals with one view-owned compressed document.
// Pattern: Worker-owned construction and event-loop ownership transfer.
// Usage: Tool details fall back here after the complete-read budget; folding and shutdown release the document.
// Related: internal/tui/session/tool_details.go, internal/storage/content/document.go, internal/storage/history/original.go.
package session

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
	"github.com/keonho-kim/meca/internal/tui/viewport"
)

const originalPageBytes = 32 << 10

var terminalOriginalBudget = content.NewBlockBudget(content.DocumentStorageBytes)

type originalDocument struct {
	reference record.EventReference
	redaction int
	document  *content.Document
}

func (a *app) releaseOriginalDocument() {
	if document := a.chat.original; document != nil {
		a.chat.original = nil
		a.fail(document.document.Close())
	}
}

func readOriginalPage(ctx context.Context, source history.OriginalReader, reference record.EventReference, cached *originalDocument, page, revision int, language locale.Language, mask func() func(string, bool) string, reserve func(int) error) (document *originalDocument, block viewport.Block, err error) {
	document = cached
	offset := max(int64(0), int64(page)*originalPageBytes-utf8.UTFMax)
	limit := originalPageBytes + 2*utf8.UTFMax
	if document == nil {
		var original history.Original
		var supported bool
		for _, field := range []history.OriginalField{history.OriginalOutput, history.OriginalChanges, history.OriginalArguments} {
			original, supported, err = source.OpenOriginal(ctx, history.OriginalSource{Tool: reference, Field: field}, reserve)
			if err != nil {
				return nil, block, err
			}
			if supported {
				break
			}
		}
		if !supported {
			return nil, block, history.ErrReadLimit
		}
		spool, openErr := content.NewDocument(offset, limit, terminalOriginalBudget)
		if openErr != nil {
			return nil, block, errors.Join(openErr, original.Close())
		}
		document = &originalDocument{reference: reference, redaction: revision, document: spool}
		err = errors.Join(content.StreamMasked(ctx, spool, original.JSON, original.Stream, mask), original.Close())
		if err == nil {
			err = spool.Finish()
		}
		if err != nil {
			return document, block, err
		}
	}
	spool := document.document
	body, err := spool.Page(offset, limit)
	if err != nil {
		return document, block, err
	}
	start := int(int64(page)*originalPageBytes - offset)
	for start > 0 && start < len(body) && !utf8.RuneStart(body[start]) {
		start--
	}
	end := min(len(body), int(int64(page+1)*originalPageBytes-offset))
	for end > start && end < len(body) && !utf8.RuneStart(body[end]) {
		end--
	}
	pages := max(1, int((spool.Bytes()+originalPageBytes-1)/originalPageBytes))
	if start > len(body) {
		return document, block, history.ErrReadLimit
	}
	header := fmt.Sprintf("%s %d/%d · Ctrl+PgUp/PgDn\n", language.Text("Page"), page+1, pages)
	block = viewport.Block{Text: header + string(body[start:end]), DetailPage: page, DetailPages: pages}
	return document, block, nil
}
