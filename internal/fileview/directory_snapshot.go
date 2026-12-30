// Purpose: Reuse immutable directory ordering under explicit byte, entry and revision bounds.
// Pattern: Reader-owned metadata cache with filesystem revalidation on every page.
// Usage: Reader.Directory copies one page and rechecks each visible target separately.
// Related: internal/fileview/directory.go, internal/fileview/reader.go.
package fileview

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

// Windows may reuse the same directory change time for rapid updates,
// including when callers restore the modification time.
const directoryStampSufficient = runtime.GOOS != "windows"

type DirectoryPage struct {
	Entries  []Entry
	More     bool
	Revision string
}
type directorySnapshot struct {
	revision string
	entries  []Entry
	bytes    int
	used     time.Time
}
type directorySnapshots struct {
	mu      sync.Mutex
	values  map[string]directorySnapshot
	pending map[string]chan struct{}
	bytes   int
}

// MetadataRevision validates the current file identity and includes native change time.
func MetadataRevision(root *os.Root, name string, info os.FileInfo) (string, error) {
	stamp, err := filemeta.ChangeStamp(root, name, info)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d/%d", directoryIdentity(info, stamp), info.Size(), info.ModTime().UnixNano(), info.Mode())))
	return fmt.Sprintf("%x", sum), nil
}
func (c *directorySnapshots) load(ctx context.Context, target Target, expected string) ([]Entry, string, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		info, err := target.Root.Stat(target.Relative)
		if err != nil {
			return nil, "", err
		}
		if !info.IsDir() {
			return nil, "", fault.Errorf(diag.FileviewInvalidDirectoryPage)
		}
		revision, err := MetadataRevision(target.Root, target.Relative, info)
		if err != nil {
			return nil, "", err
		}
		if directoryStampSufficient && expected != "" && expected != revision {
			return nil, "", fault.New(diag.Conflict, diag.ServerReadRevision)
		}
		c.mu.Lock()
		now := time.Now()
		for key, value := range c.values {
			if now.Sub(value.used) >= 30*time.Second {
				delete(c.values, key)
				c.bytes -= value.bytes
			}
		}
		if value, ok := c.values[target.Absolute]; ok && value.revision == revision {
			value.used = now
			c.values[target.Absolute] = value
			c.mu.Unlock()
			return value.entries, revision, nil
		}
		if done := c.pending[target.Absolute]; done != nil {
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-done:
				continue
			}
		}
		if c.pending == nil {
			c.pending = make(map[string]chan struct{})
		}
		done := make(chan struct{})
		c.pending[target.Absolute] = done
		c.mu.Unlock()
		entries, err := readDirectoryEntries(ctx, target)
		if err == nil {
			var after os.FileInfo
			after, err = target.Root.Stat(target.Relative)
			var next string
			if err == nil {
				next, err = MetadataRevision(target.Root, target.Relative, after)
			}
			if err == nil && next != revision {
				err = fault.New(diag.Conflict, diag.ServerReadRevision)
			}
		}
		if err == nil && !directoryStampSufficient {
			revision = listingRevision(revision, entries)
			if expected != "" && expected != revision {
				err = fault.New(diag.Conflict, diag.ServerReadRevision)
			}
		}
		c.mu.Lock()
		delete(c.pending, target.Absolute)
		close(done)
		if err == nil && directoryStampSufficient {
			c.retain(target.Absolute, revision, entries, time.Now())
		}
		c.mu.Unlock()
		return entries, revision, err
	}
}
func (c *directorySnapshots) retain(path, revision string, entries []Entry, now time.Time) {
	bytes := len(path) + cap(entries)*32
	for _, entry := range entries {
		bytes += len(entry.Name)
	}
	if old, ok := c.values[path]; ok {
		delete(c.values, path)
		c.bytes -= old.bytes
	}
	if bytes > 4<<20 {
		return
	}
	for len(c.values) >= 8 || c.bytes+bytes > 4<<20 {
		var oldest string
		for key, value := range c.values {
			if oldest == "" || value.used.Before(c.values[oldest].used) {
				oldest = key
			}
		}
		c.bytes -= c.values[oldest].bytes
		delete(c.values, oldest)
	}
	if c.values == nil {
		c.values = make(map[string]directorySnapshot)
	}
	c.values[path] = directorySnapshot{revision, entries, bytes, now}
	c.bytes += bytes
}

func directoryIdentity(info os.FileInfo, stamp int64) string {
	if dev, ino, ok := filemeta.Identity(info); ok {
		return fmt.Sprintf("%d/%d/%d", dev, ino, stamp)
	}
	return info.Name()
}

// Hash the same sorted snapshot that supplies the page. Names cannot
// contain NUL, so a one-byte type tag delimits each name unambiguously.
func listingRevision(metadata string, entries []Entry) string {
	h := sha256.New()
	h.Write([]byte(metadata))
	for _, entry := range entries {
		if entry.Directory {
			h.Write([]byte{'/'})
		}
		h.Write([]byte(entry.Name))
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
