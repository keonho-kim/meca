// Purpose: Recognize literal PowerShell output targets and serialize ambiguous writes.
// Pattern: Build-selected platform adapter.
// Usage: Scheduling hints never relax the workspace command lease.
// Related: internal/tools/local/redirects.go.
package local

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/keonho-kim/meca/internal/platform"
)

// Only accept a single literal target. Expressions, location changes, dynamic
// paths and multiple commands stay in their own wave.
var outputCommand = regexp.MustCompile(`(?i)\b(?:Set-Content|Add-Content|Out-File|Tee-Object)\b`)
var outputPath = regexp.MustCompile(`(?i)^\s*(?:-(?:LiteralPath|Path|FilePath)\s+)?(?:'([^']+)'|"([^"]+)"|([^\s'"]+))\s*$`)

func (e *Executor) literalOutputs(command string, _ bool) ([]string, bool) {
	if len(command) > 64<<10 {
		return nil, false
	}
	writer := outputCommand.FindStringIndex(command)
	cut := strings.LastIndex(command, ">")
	if cut < 0 && writer == nil {
		return nil, true
	}
	if strings.ContainsAny(command, ";\r\n`{}()") {
		return nil, false
	}
	if writer != nil {
		if cut >= 0 || outputCommand.MatchString(command[writer[1]:]) {
			return nil, false
		}
		cut = writer[1] - 1
	} else if strings.Contains(strings.TrimSuffix(command[:cut], ">"), ">") {
		return nil, false
	}
	match := outputPath.FindStringSubmatch(command[cut+1:])
	if match == nil {
		return nil, false
	}
	name := match[1] + match[2] + match[3]
	if name == "" || strings.ContainsAny(name, "$&*?[]") || strings.HasPrefix(name, "-") || !platform.ValidPath(name) {
		return nil, false
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(e.project, name)
	}
	return []string{filepath.Clean(name)}, true
}
