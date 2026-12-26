// Purpose: Read bounded text and directory pages through the existing file boundary.
// Pattern: One-shot read operation.
// Usage: Executor.Prepare creates an inspection for read_file or list_directory.
// Related: internal/tools/local/paths.go, internal/fileview/directory.go, internal/redaction/range.go.
package local

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/fileview"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/observation"
	"github.com/keonho-kim/meca/internal/tools/result"
)

type inspection struct {
	operation
	resolved string
}

// Reuse only a complete masked selection, bound to one version and range. The executor drops this slot at request end.
type recentFile struct {
	revision    string
	first, last int
	mask        int
	page        filePage
}

type filePage struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Content string `json:"content"`
	Next    string `json:"next_cursor"`
}

func (op *inspection) Execute(ctx context.Context) (tool.Result, error) {
	if err := op.claim(ctx); err != nil {
		return tool.Result{}, err
	}
	in := op.input
	cursor, err := observation.ParseFileCursor(in.Cursor)
	if err != nil {
		return tool.Result{}, err
	}
	if op.spec.Name == "list_directory" {
		if in.Path == "" {
			in.Path = "."
		}
		limit := 100
		if in.Limit != nil {
			limit = *in.Limit
		}
		if cursor.Remaining != 0 {
			return tool.Result{}, fault.New(diag.InvalidArgument, diag.InvalidFileOffset)
		}
		page, err := op.executor.Files.Directory(ctx, op.scope, in.Path, int(cursor.Offset), limit, cursor.Revision)
		status := "ok"
		if cursor.Revision != "" && (errors.Is(err, os.ErrNotExist) || fault.Code(err) == diag.Conflict) {
			status = "changed"
		} else if errors.Is(err, os.ErrNotExist) {
			status = "missing"
		} else if err != nil {
			return tool.Result{}, err
		}
		if page.Entries == nil {
			page.Entries = []fileview.Entry{}
		}
		for i := range page.Entries {
			page.Entries[i].Name = op.executor.redact(page.Entries[i].Name)
		}
		body := map[string]any{"path": op.executor.redact(in.Path), "status": status, "items": page.Entries, "next_cursor": ""}
		if page.More {
			body["next_cursor"] = observation.FileCursor{Revision: page.Revision, Offset: cursor.Offset + int64(limit)}.Encode()
		}
		return result.Encode(body, "Directory "+status)
	}
	page, err := op.read(ctx, in.Path, cursor, 128<<10)
	if err != nil {
		return tool.Result{}, err
	}
	out, err := result.Encode(page, "File "+page.Status)
	if page.Status == "ok" {
		out.ReadPath = op.resolved
	}
	return out, err
}

func (op *inspection) read(ctx context.Context, path string, cursor observation.FileCursor, limit int) (page filePage, err error) {
	e := op.executor
	page.Path = e.redact(path)
	if err = ctx.Err(); err != nil {
		return page, err
	}
	target, err := e.resolve(op.scope, path)
	if err != nil {
		return page, err
	}
	op.resolved = target.absolute
	f, err := target.root.OpenFile(target.relative, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		if cursor.Revision != "" {
			page.Status = "changed"
			return page, nil
		}
		e.observed.remember(target, "", "", "")
		page.Status = "missing"
		return page, nil
	}
	if err != nil {
		return page, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return page, err
	}
	if !info.Mode().IsRegular() {
		page.Status = "not_file"
		return page, nil
	}
	revision := fileview.MetadataRevision(info)
	size := info.Size()
	in := op.input
	if cursor.Revision != "" && cursor.Revision != revision {
		page.Status = "changed"
		return page, nil
	}
	reuse := e.redactionVersion != nil && in.Cursor == "" && (size <= int64(limit) || in.EndLine > 0)
	mask := 0
	if reuse {
		mask = e.redactionVersion()
		if entry := e.lastRead.Load(); entry != nil && entry.revision == revision && entry.mask == mask && entry.first == in.StartLine && entry.last == in.EndLine {
			same, err := op.confirm(path, target, info, revision)
			if err != nil {
				return page, err
			}
			if !same || mask != e.redactionVersion() {
				page.Status = "changed"
				return page, nil
			}
			page = entry.page
			page.Path = e.redact(path)
			e.observed.remember(target, revision, "", "")
			return page, nil
		}
	}
	start := cursor.Offset
	if start > size {
		return page, fault.New(diag.InvalidArgument, diag.InvalidFileOffset)
	}
	remaining := cursor.Remaining
	if in.EndLine > 0 {
		remaining = in.EndLine - max(in.StartLine, 1) + 1
	}
	if in.StartLine > 1 {
		reader := bufio.NewReaderSize(io.LimitReader(f, size), 32<<10)
		for line := 1; line < in.StartLine; {
			if err := ctx.Err(); err != nil {
				return page, err
			}
			part, readErr := reader.ReadSlice('\n')
			start += int64(len(part))
			if readErr == io.EOF {
				break
			}
			if readErr == nil {
				line++
			} else if readErr != bufio.ErrBufferFull {
				return page, readErr
			}
		}
	}
	const margin = redaction.MaxCredentialBytes
	base := max(0, start-margin)
	end := min(start+int64(limit), size)
	data := make([]byte, min(size, end+margin)-base)
	if _, err = f.ReadAt(data, base); err == io.EOF {
		page.Status = "changed"
		return page, nil
	} else if err != nil {
		return page, err
	}
	same, err := op.confirm(path, target, info, revision)
	if err != nil {
		return page, err
	}
	if !same {
		page.Status = "changed"
		return page, nil
	}
	lo, hi := int(start-base), int(end-base)
	if hi < len(data) {
		for hi > lo && !utf8.RuneStart(data[hi]) {
			hi--
		}
	}
	if lo < len(data) && !utf8.RuneStart(data[lo]) && start > 0 {
		return page, fault.New(diag.InvalidArgument, diag.InvalidFileOffset)
	}
	if hi == lo && end > start || !utf8.Valid(data[lo:hi]) || bytes.IndexByte(data[lo:hi], 0) >= 0 {
		page.Status = "binary"
		return page, nil
	}
	page.Status = "ok"
	more := base+int64(hi) < size
	// Carry the remaining line count so resuming never scans the prefix again.
	for pos := lo; remaining > 0 && pos < hi; {
		i := bytes.IndexByte(data[pos:hi], '\n')
		if i < 0 {
			break
		}
		pos += i + 1
		remaining--
		if remaining == 0 {
			hi = pos
			more = false
		}
	}
	if more {
		page.Next = observation.FileCursor{Revision: revision, Offset: base + int64(hi), Remaining: remaining}.Encode()
	}
	text := string(data)
	if e.redactRange != nil {
		page.Content, err = e.redactRange(text, lo, hi)
	} else if e.redact(text) != text && (lo != 0 || hi != len(text)) {
		page.Content = "[redacted]"
	} else {
		page.Content = e.redact(text[lo:hi])
	}
	if err == nil {
		if reuse && !more && mask == e.redactionVersion() {
			if len(page.Content)*2 < len(data) {
				page.Content = strings.Clone(page.Content)
			}
			e.lastRead.Store(&recentFile{revision: revision, first: in.StartLine, last: in.EndLine, mask: mask, page: page})
		}
		e.observed.remember(target, revision, "", "")
	}
	return page, err
}

func (op *inspection) confirm(path string, target target, info os.FileInfo, revision string) (bool, error) {
	current, err := op.executor.resolve(op.scope, path)
	if err != nil {
		return false, err
	}
	now, err := current.root.Stat(current.relative)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if current.absolute != target.absolute || !os.SameFile(info, now) || fileview.MetadataRevision(now) != revision {
		return false, nil
	}
	return true, nil
}
