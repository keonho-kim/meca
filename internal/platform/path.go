// Purpose: Keep native filesystem identities separate from portable file references.
// Pattern: Build-selected platform adapter.
// Usage: Scope checks, cooperative writers, SQLite and MCP.
// Related: internal/policy/path.go.
package platform

import (
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// Contains compares canonical paths, including roots and names that do not exist yet.
func Contains(parent, child string) bool {
	if runtime.GOOS == "windows" {
		rel, err := filepath.Rel(parent, child)
		return err == nil && filepath.IsLocal(rel)
	}
	return parent == child || len(parent) < len(child) && strings.HasPrefix(child, parent) &&
		(parent == "/" || child[len(parent)] == filepath.Separator)
}

// ValidPath excludes ambiguous Windows device, stream and drive-relative syntax.
// A scope must never turn a device or a network path into a local project path.
func ValidPath(path string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	path = filepath.FromSlash(path)
	volume := filepath.VolumeName(path)
	if volume != "" {
		if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(path) {
			return false
		}
		path = path[2:]
	} else if strings.HasPrefix(path, "\\") {
		return false
	}
	for name := range strings.SplitSeq(path, "\\") {
		if name == "" || name == "." || name == ".." {
			continue
		}
		// NT versions differ on reserved device stems with an extension.
		// Apply Go's platform predicate to the stem as well as the whole name.
		if stem, _, hasExt := strings.Cut(name, "."); hasExt && stem != "" && !filepath.IsLocal(strings.TrimRight(stem, " ")) {
			return false
		}
		if strings.ContainsAny(name, "<>:\"|?*") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || !filepath.IsLocal(name) {
			return false
		}
	}
	return true
}

// FileURL serializes absolute paths without treating a Windows drive as a URL scheme.
func FileURL(path string) *url.URL {
	u := &url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if runtime.GOOS == "windows" {
		if strings.HasPrefix(u.Path, "//") {
			host, p, _ := strings.Cut(u.Path[2:], "/")
			u.Host, u.Path = host, "/"+p
		} else if filepath.VolumeName(path) != "" {
			u.Path = "/" + u.Path
		}
	}
	return u
}
