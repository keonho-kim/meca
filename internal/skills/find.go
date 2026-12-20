// Purpose: Search authorized skill directories without a resident document index.
// Pattern: Candidate discovery followed by confined reads and bounded ranking.
// Usage: Code Mode and meca develop use Search for technical keywords.
// Related: internal/skills/files.go, internal/tools/searchbin/search.go.
package skills

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/skills/instruction"
	"github.com/keonho-kim/meca/internal/skills/search"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
)

type Discovery struct {
	Items      []search.Match `json:"items"`
	NextCursor string         `json:"next_cursor"`
}

func (r *Reader) Discover(ctx context.Context, query, cursor string) (Discovery, error) {
	if query != "" {
		hits, err := r.Search(ctx, "", query)
		return Discovery{Items: hits}, err
	}
	page, err := r.List(ctx, cursor, 32)
	if err != nil {
		return Discovery{}, err
	}
	result := Discovery{Items: make([]search.Match, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, m := range page.Items {
		result.Items = append(result.Items, search.Match{ID: m.ID, Path: "SKILL.md", Title: m.Name, Excerpt: m.Description, ManualOnly: m.ManualOnly})
	}
	return result, nil
}

func (r *Reader) Search(ctx context.Context, scope, query string) ([]search.Match, error) {
	if len(query) > 256 || strings.TrimSpace(query) == "" {
		return nil, ErrInvalid
	}
	version := r.version()
	entries, _, _, err := r.catalog(ctx, nil)
	if err != nil {
		return nil, err
	}
	q := search.New(query)
	terms := q.Patterns()
	if len(terms) == 0 {
		return []search.Match{}, nil
	}
	release, err := searchbin.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	for len(entries) > 0 {
		n := min(32, len(entries))
		if err := r.searchBatch(ctx, entries[:n], scope, terms, q); err != nil {
			return nil, err
		}
		entries = entries[n:]
	}
	if version != r.version() {
		return nil, ErrInvalid
	}
	return q.Results(), ctx.Err()
}

func (r *Reader) searchBatch(ctx context.Context, entries []catalogEntry, scope string, terms []string, q *search.Query) (err error) {
	type guide struct {
		root *os.Root
		id   string
	}
	guides := map[string]guide{}
	var paths []string
	for _, entry := range entries {
		if entry.ManualOnly || scope != "" && entry.ID != scope {
			continue
		}
		dir, source, err := r.resolve(ctx, instruction.Selector{ID: entry.ID})
		if err != nil {
			return err
		}
		root, actual, err := r.openRoot(ctx, dir)
		if err != nil {
			return err
		}
		defer root.Close()
		doc, err := r.documentAt(ctx, root, dir, source, actual, false)
		if err != nil {
			return err
		}
		if doc.ManualOnly {
			continue
		}
		q.Add(doc.ID, "SKILL.md", doc.Description, doc.Body)
		paths = append(paths, actual)
		guides[actual] = guide{root, doc.ID}
	}
	if len(paths) == 0 {
		return nil
	}
	var buf []byte
	return searchbin.Files(ctx, r.home, paths, terms, MaxDocumentBytes, func(file string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir := filepath.Dir(file)
		for {
			if g, ok := guides[dir]; ok {
				path, err := filepath.Rel(dir, file)
				if err != nil {
					return err
				}
				if path == "SKILL.md" || !validResourcePath(path) || strings.ContainsAny(path, "\r\n\t") || r.clean(path) != path {
					return nil
				}
				f, err := openRegular(g.root, path, MaxDocumentBytes)
				if err != nil {
					return err
				}
				defer f.Close()
				info, err := f.Stat()
				if err != nil {
					return err
				}
				if info.Size() > MaxDocumentBytes {
					return ErrLimit
				}
				if int64(cap(buf)) < info.Size() {
					buf = make([]byte, max(8192, info.Size()))
				}
				data := buf[:info.Size()]
				if _, err = io.ReadFull(f, data); err != nil {
					return err
				}
				after, err := g.root.Lstat(path)
				if err != nil {
					return err
				}
				if !os.SameFile(info, after) || info.Size() != after.Size() || resourceChangedAt(info) != resourceChangedAt(after) {
					return ErrInvalid
				}
				if utf8.Valid(data) {
					q.Add(g.id, path, "", r.clean(string(data)))
				}
				return nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				return ErrInvalid
			}
			dir = parent
		}
	})
}
