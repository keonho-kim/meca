//go:build !windows

// Purpose: Sample the private browser tree without reading process arguments or page data.
// Pattern: Optional debug observation over a bounded host process snapshot.
// Usage: Document and interactive controllers pass their owned browser or helper PID.
// Related: internal/tools/browser/session.go, internal/tools/browser/chromium/render.go.
package telemetry

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
)

func Enabled(ctx context.Context) bool { return diagnostics.Enabled(ctx, diag.BrowserResident) }

func Observe(ctx context.Context, root int, operation string) {
	if root <= 1 || !Enabled(ctx) {
		return
	}
	ctx, stop := context.WithTimeout(ctx, 250*time.Millisecond)
	defer stop()
	cmd := exec.CommandContext(ctx, "/bin/ps", "-A", "-o", "pid=,ppid=,rss=")
	cmd.Env = []string{"LC_ALL=C"}
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	type node struct {
		pid int
		kb  int64
	}
	children := make(map[int][]node)
	var first node
	limit := io.LimitedReader{R: pipe, N: 2 << 20}
	lines := bufio.NewScanner(&limit)
	for lines.Scan() {
		cols := strings.Fields(lines.Text())
		if len(cols) != 3 {
			continue
		}
		pid, a := strconv.Atoi(cols[0])
		parent, b := strconv.Atoi(cols[1])
		kb, c := strconv.ParseInt(cols[2], 10, 48)
		if a != nil || b != nil || c != nil || kb < 0 {
			continue
		}
		current := node{pid, kb}
		if pid == root {
			first = current
		} else {
			children[parent] = append(children[parent], current)
		}
	}
	if limit.N == 0 || lines.Err() != nil {
		stop()
	}
	if cmd.Wait() != nil || ctx.Err() != nil || first.pid == 0 {
		return
	}
	tree := []node{first}
	var bytes int64
	for i := 0; i < len(tree); i++ {
		item := tree[i]
		bytes += item.kb << 10
		tree = append(tree, children[item.pid]...)
		delete(children, item.pid)
	}
	diagnostics.Log(ctx, diag.BrowserResident, "component", "browser", "operation", operation, "bytes", bytes, "count", len(tree))
}
