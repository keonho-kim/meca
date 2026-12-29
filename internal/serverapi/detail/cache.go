// Purpose: Page one masked public detail document without reloading its original for every request.
// Pattern: Revision-bound document slot with bounded memory and indexed compressed blocks.
// Usage: The cache pool lends a slot; session cleanup releases its retained document.
// Related: internal/serverapi/detail/document.go, internal/commands/server/detail.go.
package detail

import (
	"context"
	"errors"

	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
	"github.com/keonho-kim/meca/internal/storage/history"
)

type Request struct {
	File, FileRevision string
	LoadText           func(func(int) error) (string, error)
	Expected           string
	Session            string
	Source             server.DetailSource
	Version            func() int
	NewMask            func() func(string, bool) string
	Load               func(func(int) error) (server.DetailOriginal, error)
	OpenOriginal       func(func(int) error) (history.Original, bool, error)
}

type documentCache struct {
	budget   *content.BlockBudget
	gate     chan struct{}
	session  string
	source   server.DetailSource
	version  int
	document *content.Document
}

func (c *documentCache) Read(ctx context.Context, request Request, offset int64, limit int) ([]byte, int64, error) {
	if offset < 0 || limit < 1 || limit > 64<<10 {
		return nil, 0, faults.New(diagcatalog.InvalidArgument, diagcatalog.DetailDetailOffsetMustBeNonnegativeAndLimit)
	}
	select {
	case c.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	defer func() { <-c.gate }()
	for range 2 {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		version := request.Version()
		if c.document != nil && c.session == request.Session && c.source == request.Source && c.version == version {
			page, err := c.document.Page(offset, limit)
			return page, c.document.Bytes(), err
		}
		if err := c.clear(); err != nil {
			return nil, 0, err
		}
		spool, err := content.NewDocument(offset, limit, c.budget)
		if err != nil {
			return nil, 0, err
		}
		if err := loadDocument(ctx, spool, request); err != nil {
			return nil, 0, errors.Join(err, spool.Close())
		}
		if err := spool.Finish(); err != nil {
			return nil, 0, errors.Join(err, spool.Close())
		}
		if spool.Failure() != nil {
			diagnostics.Log(ctx, diagcatalog.DetailCacheBypassed, "error_code", faults.Code(spool.Failure()))
		}
		if err := ctx.Err(); err != nil {
			return nil, 0, errors.Join(err, spool.Close())
		}
		if version != request.Version() {
			if err := spool.Close(); err != nil {
				return nil, 0, err
			}
			continue
		}
		page, err := spool.Page(offset, limit)
		if err != nil {
			return nil, 0, errors.Join(err, spool.Close())
		}
		total := spool.Bytes()
		if spool.Cached() {
			c.document = spool
			c.session, c.source, c.version = request.Session, request.Source, version
		} else {
			err = spool.Close()
		}
		return page, total, err
	}
	return nil, 0, faults.Errorf(diagcatalog.DetailMaskChanged)
}

// The original is transient. Keep its reservation until the masked document
// has reached the bounded cache or private spool, then discard all references.
func loadDocument(ctx context.Context, spool *content.Document, request Request) error {
	memory := processmemory.NewPayloadLease()
	defer memory.Close()
	if request.OpenOriginal != nil {
		original, supported, err := request.OpenOriginal(memory.Resize)
		if err != nil {
			return err
		}
		if supported {
			return errors.Join(writeOriginalView(ctx, spool, original, request), original.Close())
		}
	}
	if request.LoadText != nil {
		text, err := request.LoadText(memory.Resize)
		if err != nil {
			return err
		}
		return writePlainText(ctx, spool, text, request.NewMask)
	}
	original, err := request.Load(memory.Resize)
	if err != nil {
		return err
	}
	return writeView(ctx, spool, original, request.Source, request.NewMask)
}

func (c *documentCache) clear() error {
	document := c.document
	c.document = nil
	c.session = ""
	if document != nil {
		return document.Close()
	}
	return nil
}
func (c *documentCache) CloseSession(session string) error {
	c.gate <- struct{}{}
	defer func() { <-c.gate }()
	if c.session != session {
		return nil
	}
	return c.clear()
}
func (c *documentCache) Close() error {
	c.gate <- struct{}{}
	defer func() { <-c.gate }()
	return c.clear()
}
