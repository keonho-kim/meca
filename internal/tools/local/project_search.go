// Purpose: Return bounded search excerpts from the same guarded project as file reads.
// Pattern: Candidate locations followed by a verified, masked read.
// Usage: tools.io search can run alongside other reads without claiming the shell.
// Related: internal/tools/searchbin/project.go, internal/tools/local/inspection.go.
package local

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	"github.com/keonho-kim/meca/internal/tools/result"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
)

type projectSearch struct{ operation }
type searchEntry struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

func (op *projectSearch) Execute(ctx context.Context) (tool.Result, error) {
	if err := op.claim(ctx); err != nil {
		return tool.Result{}, err
	}
	e := op.executor
	root, err := e.resolve(policy.Directory, op.input.Path)
	if err != nil {
		return tool.Result{}, err
	}
	info, err := root.root.Lstat(root.relative)
	if err != nil {
		return tool.Result{}, err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return tool.Result{}, fault.Errorf(diag.SearchFailed)
	}
	var page struct {
		Entries   []searchEntry `json:"entries"`
		Truncated bool          `json:"truncated"`
	}
	page.Entries = []searchEntry{}
	// Charge the response to this decision, with space for JSON escaping
	// inside a host response. Keep a single masked read buffer per search.
	budget := tool.OutputRoom(ctx, maxProjectedText)
	// os.Root confines every open. Only projects containing protected state
	// need a second, per-file canonical check for aliases to that state.
	private := e.boundary.OverlapsProtected(e.project)
	var current *os.File
	var relative string
	defer func() {
		if current != nil {
			current.Close()
		}
	}()
	width := max(utf8.UTFMax, min(budget, max(os.Getpagesize(), len(op.input.Query))))
	scratch := make([]byte, width+2*redaction.MaxCredentialBytes)
	partial, err := searchbin.Project(ctx, e.home, root.absolute, op.input.Query, op.input.Language, func(hit searchbin.Match) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if budget <= 0 {
			return io.EOF
		}
		hit.Path = filepath.Clean(hit.Path)
		if current == nil || current.Name() != hit.Path {
			if current != nil {
				current.Close()
				current = nil
			}
			if !filesystem.Within(root.absolute, hit.Path) {
				return fault.Errorf(diag.SearchOutput)
			}
			if private {
				actual, err := e.boundary.ReadTarget(hit.Path)
				if err != nil || actual != hit.Path {
					return nil
				}
			}
			name, err := filepath.Rel(e.project, hit.Path)
			if err != nil || !filepath.IsLocal(name) {
				return fault.Errorf(diag.SearchOutput)
			}
			f, err := filemeta.OpenLeaf(e.projectRoot, name, os.O_RDONLY, 0)
			if err != nil {
				page.Truncated = true
				return nil
			}
			stat, err := f.Stat()
			if err != nil || !stat.Mode().IsRegular() {
				f.Close()
				page.Truncated = true
				return nil
			}
			current = f
			relative = e.redact(filepath.ToSlash(name))
		}
		text, clipped, err := e.searchExcerpt(current, hit, scratch)
		if err != nil {
			return err
		}
		page.Truncated = page.Truncated || clipped
		if text == "" {
			return nil
		}
		budget -= len(relative) + len(text) + 48
		if budget < 0 {
			return io.EOF
		}
		page.Entries = append(page.Entries, searchEntry{relative, hit.Line, text})
		return nil
	})
	if err != nil {
		return tool.Result{}, err
	}
	if err := e.boundary.Check(); err != nil {
		return tool.Result{}, err
	}
	page.Truncated = page.Truncated || partial
	return result.Encode(page, "Project search")
}

// Do not return subprocess text. Check the matched bytes against a pinned
// descriptor and include a credential margin even around a clipped excerpt.
// A search does not authorize a later full-file replacement.
func (e *Executor) searchExcerpt(f *os.File, hit searchbin.Match, buf []byte) (string, bool, error) {
	width := len(buf) - 2*redaction.MaxCredentialBytes
	base := max(0, hit.Offset-redaction.MaxCredentialBytes-int64(width/4))
	n, err := f.ReadAt(buf, base)
	if err != nil && err != io.EOF {
		return "", false, err
	}
	buf = buf[:n]
	at := int(hit.Offset - base)
	needle := hit.Text[:min(len(hit.Text), width)]
	if at < 0 || at >= n || !bytes.HasPrefix(buf[at:], []byte(needle)) {
		return "", true, nil
	}
	lo := bytes.LastIndexByte(buf[:at], '\n') + 1
	start := max(lo, at-width/4)
	for start < at && !utf8.RuneStart(buf[start]) {
		start++
	}
	end := at + len(needle)
	if i := bytes.IndexByte(buf[end:], '\n'); i >= 0 {
		end += i
	} else {
		end = n
	}
	clipped := start != lo || end-start > width || len(hit.Text) > width
	hi := min(end, start+width)
	for hi > start && hi < n && !utf8.RuneStart(buf[hi]) {
		hi--
	}
	if !utf8.Valid(buf[start:hi]) || bytes.IndexByte(buf[start:hi], 0) >= 0 {
		return "", true, nil
	}
	text, err := e.maskInterval(string(buf), start, hi)
	return strings.Clone(strings.TrimSuffix(text, "\r")), clipped, err
}
