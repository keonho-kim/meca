// Purpose: Avoid reattaching every unchanged database on cold project listings.
// Pattern: Disposable, bounded project metadata snapshot checked against database and WAL identity.
// Usage: A project scan seeds the existing process LRU and publishes only changed entries.
// Related: internal/storage/sqlite/conversation_scan.go, internal/storage/sqlite/conversation_reader.go.
package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/filemeta"
	session "github.com/keonho-kim/meca/internal/storage/session"
)

const hintFile = ".catalog-v1"
const maxHintBytes = 4 << 20

type titleHint struct {
	Stamp        string
	Conversation session.Conversation
}

type titleCache struct {
	directory string
	rows      map[string]titleHint
	dirty     bool
}

func catalogVersion() string {
	h := sha256.New()
	for _, v := range requiredSchemaRevisions {
		h.Write(v.checksum[:])
	}
	return fmt.Sprintf("%d:%x", schemaVersion, h.Sum(nil))
}

func (c *titleCache) read(first conversationFile) {
	catalogMetadata.mu.Lock()
	entry := catalogMetadata.entries[first.path]
	warm := entry != nil && time.Since(entry.Value.(*metadataEntry).used) < 30*time.Second
	catalogMetadata.mu.Unlock()
	if warm {
		return
	}
	directory := filepath.Dir(first.path)
	c.directory = directory
	c.rows = make(map[string]titleHint)
	file, err := filemeta.OpenLeaf(nil, filepath.Join(directory, hintFile), os.O_RDONLY, 0)
	if err != nil {
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > maxHintBytes || !filemeta.Private(file.Name(), stat) {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxHintBytes+1))
	if err != nil || len(raw) > maxHintBytes {
		return
	}
	var saved struct {
		Version string
		Rows    map[string]titleHint
	}
	if json.Unmarshal(raw, &saved) == nil && saved.Version == catalogVersion() && saved.Rows != nil && len(saved.Rows) <= maxProjectSessions {
		c.rows = saved.Rows
	}
}

func (c *titleCache) seed(job conversationFile) {
	row, ok := c.rows[job.id]
	if !ok {
		return
	}
	value := row.Conversation
	if value.ID != job.id || value.Unavailable != "" || !utf8.ValidString(value.Summary) || len(value.Summary) > 320 || session.CheckProject(value.ProjectRoot, value.DisplayRoot) != nil {
		return
	}
	group, err := session.ProjectKey(value.ProjectRoot)
	if err != nil || group != job.group {
		return
	}
	updated, err := time.Parse(time.RFC3339Nano, value.Updated)
	if err != nil {
		return
	}
	// Reader.Read still validates the live file and stamp before using this hint.
	catalogMetadata.put(job.path, row.Stamp, conversationResult{conversation: value, updated: updated}, time.Now())
}

func (c *titleCache) save(ctx context.Context) {
	if c.directory == "" || ctx.Err() != nil {
		return
	}
	rows := make(map[string]titleHint)
	catalogMetadata.mu.Lock()
	for path, element := range catalogMetadata.entries {
		if filepath.Dir(path) != c.directory {
			continue
		}
		entry := element.Value.(*metadataEntry)
		v := entry.result.conversation
		if v.Unavailable == "" {
			// Compare only fields that survive the on-disk round trip.
			v.LastRequest, v.RequestImage, v.RequestClipped = "", false, false
			row := titleHint{entry.stamp, v}
			rows[v.ID] = row
			if c.rows[v.ID] != row {
				c.dirty = true
			}
		}
	}
	catalogMetadata.mu.Unlock()
	if len(rows) < 16 || !c.dirty && len(rows) == len(c.rows) {
		return
	}
	raw, err := json.Marshal(struct {
		Version string
		Rows    map[string]titleHint
	}{catalogVersion(), rows})
	if err != nil || len(raw) > maxHintBytes || ctx.Err() != nil {
		return
	}
	// Failure to cache must not make a readable conversation unavailable.
	_ = statefs.Write(c.directory, hintFile, raw)
}
