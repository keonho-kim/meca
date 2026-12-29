// Purpose: Retain a bounded paged document with compressed spill and a streaming fallback when caching is unavailable.
// Pattern: Caller-owned immutable document after Finish.
// Usage: API and terminal views write masked originals, page selected bytes and Close on eviction.
// Related: internal/storage/content/archive.go, internal/serverapi/detail/cache.go, internal/tui/session/original_document.go.
package content

import (
	"errors"
	"os"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/storage/capacity"
)

const DocumentMemoryBytes = 64 << 10
const DocumentStorageBytes = 64 << 20

type Document struct {
	archive                     *blockArchive
	budget                      *BlockBudget
	memory, page                []byte
	file                        *os.File
	total, offset               int64
	limit                       int
	cacheable, finished, closed bool
	failure, cleanupErr         error
}

func NewDocument(offset int64, limit int, budget *BlockBudget) (*Document, error) {
	if offset < 0 || limit < 1 || limit > 64<<10 {
		return nil, fault.New(diag.InvalidArgument, diag.DetailDetailOffsetMustBeNonnegativeAndLimit)
	}
	return &Document{offset: offset, limit: limit, budget: budget, cacheable: true}, nil
}

func (s *Document) Write(body []byte) (int, error) {
	if s.closed || s.finished {
		return 0, os.ErrClosed
	}
	start, end := max(s.offset, s.total), min(s.offset+int64(s.limit), s.total+int64(len(body)))
	if start < end {
		s.page = append(s.page, body[start-s.total:end-s.total]...)
	}
	s.total += int64(len(body))
	if !s.cacheable {
		return len(body), nil
	}
	if s.file == nil && len(s.memory)+len(body) <= DocumentMemoryBytes {
		s.memory = append(s.memory, body...)
		return len(body), nil
	}
	if s.file == nil {
		if err := capacity.CheckFree(os.TempDir(), (1<<30)+DocumentStorageBytes); err != nil {
			s.disable(err)
			return len(body), nil
		}
		file, err := os.CreateTemp("", "meca-original-*")
		if err != nil {
			s.disable(err)
			return len(body), nil
		}
		if err := os.Remove(file.Name()); err != nil {
			s.cleanupErr = errors.Join(file.Close(), os.Remove(file.Name()))
			s.disable(err)
			return len(body), nil
		}
		s.file = file
		// The document owns the file. Its archive owns the codec and budget.
		s.archive = &blockArchive{file: file, budget: s.budget, maximum: DocumentStorageBytes}
		if _, err := s.archive.Write(s.memory); err != nil {
			s.disable(err)
		}
		s.memory = nil
	}
	if s.cacheable {
		if _, err := s.archive.Write(body); err != nil {
			s.disable(err)
		}
	}
	return len(body), nil
}

func (s *Document) releaseStorage() {
	if s.archive != nil {
		s.archive.Close()
		s.archive = nil
	}
	if s.file != nil {
		s.cleanupErr = errors.Join(s.cleanupErr, s.file.Close())
		s.file = nil
	}
	s.memory = nil
}

func (s *Document) disable(cause error) {
	s.failure = errors.Join(s.failure, cause)
	s.releaseStorage()
	s.cacheable = false
}

func (s *Document) Finish() error {
	if s.closed {
		return os.ErrClosed
	}
	if !s.finished && s.archive != nil {
		if err := s.archive.Finish(); err != nil {
			s.disable(err)
		}
	}
	s.finished = true
	return s.cleanupErr
}

func (s *Document) Bytes() int64   { return s.total }
func (s *Document) Cached() bool   { return s.finished && s.cacheable && !s.closed }
func (s *Document) Failure() error { return s.failure }

func (s *Document) Page(offset int64, limit int) ([]byte, error) {
	if s.closed || !s.finished {
		return nil, os.ErrClosed
	}
	if offset < 0 || offset > s.total || limit < 1 || limit > 64<<10 {
		return nil, fault.New(diag.InvalidArgument, diag.DetailDetailOffsetExceedsOriginal)
	}
	if !s.cacheable {
		if offset != s.offset || limit != s.limit {
			return nil, os.ErrNotExist
		}
		return append([]byte(nil), s.page...), nil
	}
	end := min(s.total, offset+int64(limit))
	if s.file == nil {
		return append([]byte(nil), s.memory[offset:end]...), nil
	}
	body := make([]byte, end-offset)
	if _, err := s.archive.ReadAt(body, offset); err != nil {
		return nil, err
	}
	return body, nil
}

func (s *Document) Close() error {
	if s.closed {
		return s.cleanupErr
	}
	s.closed = true
	s.releaseStorage()
	s.page = nil
	return s.cleanupErr
}
