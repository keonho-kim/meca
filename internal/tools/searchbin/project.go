// Purpose: Stream project match positions from ripgrep and ast-grep without a shell.
// Pattern: Two native protocols, one read-only consumer with backpressure.
// Usage: Local project search reopens each candidate through its filesystem boundary.
// Related: internal/tools/searchbin/search.go, internal/tools/local/project_search.go.
package searchbin

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// Match locates the beginning of a match in the original file.
type Match struct {
	Path   string
	Line   int
	Offset int64
	Text   string
}

// Project streams one scope, stopping early when visit returns io.EOF.
// The boolean distinguishes a partial result from a complete empty search.
func Project(ctx context.Context, home, root, query, language string, visit func(Match) error) (bool, error) {
	release, err := Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	engine := ripgrep
	args := []string{"--no-config", "--no-follow", "--no-mmap", "--no-encoding", "--json", "-j", "2", "-F"}
	if language != "" {
		engine = astGrep
		args = []string{"run", "--custom-languages=ignore", "--json=stream", "-j", "2", "--lang=" + language, "--pattern=" + query}
	} else {
		if strings.Contains(query, "\n") {
			args = append(args, "--multiline")
		}
		args = append(args, "-e", query)
	}
	path, err := engine.Resolve(ctx, home)
	if err != nil {
		return false, fault.Errorf(diag.SearchRuntime, err)
	}
	args = append(args, "--", root)
	err = stream(ctx, path, args, bufio.ScanLines, func(raw []byte) error {
		hit, err := position(raw, query, language != "")
		if err != nil || hit.Path == "" {
			return err
		}
		return visit(hit)
	})
	if errors.Is(err, io.EOF) || errors.Is(err, bufio.ErrTooLong) {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return false, err
		}
		if language != "" {
			return false, fault.New(diag.InvalidArgument, diag.SearchPattern)
		}
		return false, fault.Errorf(diag.SearchFailed)
	}
	return false, nil
}

func position(raw []byte, query string, syntax bool) (Match, error) {
	if syntax {
		var node struct {
			File, Text string
			Range      struct {
				Start      struct{ Line int }
				ByteOffset struct{ Start int64 }
			}
		}
		if json.Unmarshal(raw, &node) != nil || node.File == "" {
			return Match{}, fault.Errorf(diag.SearchOutput)
		}
		return Match{node.File, node.Range.Start.Line + 1, node.Range.ByteOffset.Start, node.Text}, nil
	}
	var row struct {
		Type string
		Data struct {
			Path, Lines struct{ Text string }
			Line        int   `json:"line_number"`
			Start       int64 `json:"absolute_offset"`
		}
	}
	if json.Unmarshal(raw, &row) != nil {
		return Match{}, fault.Errorf(diag.SearchOutput)
	}
	if row.Type != "match" {
		return Match{}, nil
	}
	d := row.Data
	// Ignore non-UTF-8 paths and binary lines, which rg reports as base64.
	at := strings.Index(d.Lines.Text, query)
	if at < 0 || d.Path.Text == "" {
		return Match{}, nil
	}
	return Match{d.Path.Text, d.Line, d.Start + int64(at), query}, nil
}
