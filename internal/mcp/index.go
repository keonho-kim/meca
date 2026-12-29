// Purpose: Resolve enabled MCP names and revisions without retaining large launch arguments.
// Pattern: Immutable per-workspace index invalidated by file identity, size or modification.
// Usage: Runtime operations check the current index before admission and again at execution.
// Related: internal/mcp/config.go, internal/mcp/operations.go, internal/mcp/runtime.go.
package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/keonho-kim/meca/internal/filemeta"
)

type settingsSnapshot struct {
	mu      sync.Mutex
	current *serverIndex
}
type serverIndex struct {
	info       os.FileInfo
	entries    []entry
	names      string
	byName     map[string]int
	byRevision map[string]int
	compact    bool
}

func (r *Runtime) index() (*serverIndex, error) {
	index, _, err := r.settingsView(false)
	return index, err
}

func (r *Runtime) load() ([]entry, error) {
	_, entries, err := r.settingsView(true)
	return entries, err
}

func (r *Runtime) lookup(s Server, opening bool) (entry, error) {
	index, err := r.index()
	if err != nil {
		return entry{}, err
	}
	i, ok := index.byRevision[s.Revision]
	if !ok {
		return entry{}, stale()
	}
	e := index.entries[i]
	if e.Name != s.Name || s.Scope != "" && e.Scope != s.Scope {
		return entry{}, stale()
	}
	if !opening || !index.compact || e.Transport != "stdio" {
		return e, nil
	}
	entries, err := r.load()
	if err != nil {
		return entry{}, err
	}
	if i >= len(entries) || entries[i].Revision != s.Revision || entries[i].Name != e.Name || entries[i].Scope != e.Scope || entries[i].Transport != e.Transport || !r.enabled(entries[i]) {
		return entry{}, stale()
	}
	return entries[i], nil
}

func (r *Runtime) settingsView(full bool) (*serverIndex, []entry, error) {
	cache := &r.settings
	cache.mu.Lock()
	defer cache.mu.Unlock()
	path := filepath.Join(r.dir, "servers.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		cache.current = nil
		return &serverIndex{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if old := cache.current; old != nil && (!full || !old.compact) && filemeta.SameSnapshot(old.info, info) {
		return old, old.entries, nil
	}
	cache.current = nil
	entries, err := readSettings(path, info)
	if err != nil {
		return nil, nil, err
	}
	idx := &serverIndex{info: info, entries: entries, byName: make(map[string]int), byRevision: make(map[string]int)}
	if info.Size() > 256<<10 {
		idx.compact = true
		idx.entries = make([]entry, len(entries))
	}
	for i, e := range entries {
		if idx.compact {
			e.Args = nil
			idx.entries[i] = e
		}
		if !r.enabled(e) {
			continue
		}
		if _, ok := idx.byRevision[e.Revision]; ok {
			return nil, nil, invalid("duplicate server revision")
		}
		idx.byRevision[e.Revision] = i
		for _, key := range []string{e.Name, e.handle()} {
			if _, ok := idx.byName[key]; ok {
				idx.byName[key] = -1
			} else {
				idx.byName[key] = i
			}
		}
	}
	idx.names = r.preview(entries)
	cache.current = idx
	return idx, entries, nil
}

func (r *Runtime) preview(entries []entry) string {
	var names strings.Builder
	count := 0
	for _, e := range entries {
		if !r.enabled(e) {
			continue
		}
		if count == 12 || names.Len()+len(e.Name)+2 > 256 {
			names.WriteString(", …")
			break
		}
		if count > 0 {
			names.WriteString(", ")
		}
		names.WriteString(e.Name)
		count++
	}
	return names.String()
}

func readSettings(path string, info os.FileInfo) ([]entry, error) {
	if !info.Mode().IsRegular() || info.Size() > settingsLimit {
		return nil, invalid("servers.json")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(actual, info) || actual.Size() != info.Size() {
		return nil, stale()
	}
	body := make([]byte, info.Size())
	_, err = io.ReadFull(f, body)
	if err != nil {
		return nil, err
	}
	var entries []entry
	if json.Unmarshal(body, &entries) != nil || entries == nil || len(entries) > 512 {
		return nil, invalid("servers.json")
	}
	for _, e := range entries {
		if validate(e.Server) != nil || e.Revision == "" || (e.Project == "") != (e.Scope == "global") {
			return nil, invalid("saved server")
		}
	}
	return entries, nil
}
