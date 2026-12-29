// Purpose: Find mentionable files and directories below the pinned project root.
// Pattern: Cancellable name-only search with a bounded result set.
// Usage: Terminal and server call Suggestions, then insert the same Markdown link.
// Related: internal/fileview/reader.go, internal/commands/server/workspace.go.
package fileview

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/policy"
)

var escapeLabel = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "$", "\\$", "`", "\\`")
var escapeTarget = strings.NewReplacer("(", "%28", ")", "%29", ":", "%3A")

func (e Entry) Markdown() string {
	name := e.Name
	if e.Directory {
		name += "/"
	}
	label := escapeLabel.Replace(name)
	target := (&url.URL{Path: name}).EscapedPath()
	target = escapeTarget.Replace(target)
	return "[" + label + "](" + target + ")"
}

func (r *Reader) Suggestions(ctx context.Context, query string) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(query) > 1024 {
		return nil, fault.Errorf(diag.FileviewInvalidDirectoryPage)
	}
	if err := r.mentions.gate.Acquire(ctx, 1); err != nil {
		return nil, err
	}
	defer r.mentions.release()
	base, err := r.resolve(policy.Directory, ".")
	if err != nil {
		return nil, err
	}
	root, err := base.Root.OpenRoot(base.Relative)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	query = strings.TrimSuffix(filepath.ToSlash(query), "/")

	search := mentionSearch{reader: r, root: root, query: query, dependencies: strings.Contains(query, "node_modules"), hits: make([]hit, 0, mentionLimit+1)}
	if err = search.walk(ctx, ".", ""); err != nil {
		return nil, err
	}
	// Guard only the winners in the common case. If a candidate is private,
	// repeat once with eager checks so it cannot displace a visible result.
	for _, h := range search.hits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !search.visible(h.entry.Name) {
			search.hits = search.hits[:0]
			search.guard = true
			if err = search.walk(ctx, ".", ""); err != nil {
				return nil, err
			}
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.check != nil {
		if err := r.check(); err != nil {
			return nil, err
		}
	}
	entries := make([]Entry, len(search.hits))
	for i, v := range search.hits {
		entries[i] = v.entry
		entries[i].Name = strings.Clone(v.entry.Name)
	}
	return entries, nil
}

const mentionLimit = 20

type hit struct {
	entry Entry
	score int
}
type mentionSearch struct {
	reader       *Reader
	root         *os.Root
	query        string
	dependencies bool
	guard        bool
	hits         []hit
}

func (s *mentionSearch) visible(path string) bool {
	r := s.reader
	_, err := r.target(policy.Directory, path)
	return err == nil && (r.redact == nil || r.redact(path) == path)
}

func (s *mentionSearch) walk(ctx context.Context, dir, prefix string) error {
	query := s.query
	inDir := strings.Contains(prefix, query)
	// A relative path can match across the last slash only at this boundary.
	split := strings.LastIndexByte(query, '/') + 1
	boundary := split > 0 && strings.HasSuffix(prefix, query[:split])
	startsPath := strings.HasPrefix(prefix, query) || (boundary && len(prefix) == split)
	err := s.reader.mentions.directory(ctx, s.root, dir, func(base string, folder bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if folder && (base == ".git" || base == "node_modules" && !s.dependencies) {
			return nil
		}
		match := inDir || (split == 0 && strings.Contains(base, query)) || (boundary && strings.HasPrefix(base, query[split:]))
		if match {
			s.offer(prefix, base, folder, startsPath)
		}
		if folder && query != "" {
			name := prefix + base
			return s.walk(ctx, name, name+"/")
		}
		return nil
	})
	if dir != "." && ctx.Err() == nil {
		return nil
	}
	return err
}

func (s *mentionSearch) offer(prefix, base string, folder, startsPath bool) {
	query, hits := s.query, s.hits
	rank := 3
	switch {
	case len(prefix)+len(base) == len(query):
		rank = 0
	case strings.HasPrefix(base, query):
		rank = 1
	case startsPath || strings.Contains(base, query):
		rank = 2
	}
	if len(hits) == mentionLimit {
		last := hits[mentionLimit-1]
		if rank > last.score || (rank == last.score && last.entry.Directory && !folder) {
			return
		}
	}
	name := prefix + base
	h := hit{Entry{Name: name, Directory: folder}, rank}
	at, _ := slices.BinarySearchFunc(hits, h, func(a, b hit) int {
		if a.score != b.score {
			return a.score - b.score
		}
		if a.entry.Directory != b.entry.Directory {
			if a.entry.Directory {
				return -1
			}
			return 1
		}
		if len(a.entry.Name) != len(b.entry.Name) {
			return len(a.entry.Name) - len(b.entry.Name)
		}
		return strings.Compare(a.entry.Name, b.entry.Name)
	})
	if at < mentionLimit && (!s.guard || s.visible(name)) {
		hits = slices.Insert(hits, at, h)
		s.hits = hits[:min(len(hits), mentionLimit)]
	}
}
