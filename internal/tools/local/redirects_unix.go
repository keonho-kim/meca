//go:build !windows

// Purpose: Identify output redirections with the POSIX shell parser.
// Pattern: Build-selected platform adapter.
// Usage: Used for scheduling hints only.
// Related: internal/tools/local/redirects.go.
package local

import (
	"context"
	"github.com/keonho-kim/meca/internal/agent/tool"

	"path/filepath"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Compound scripts can change directories. Only use a single command for
// scope checks, while the scheduler can separate potentially conflicting waves.
func (e *Executor) literalOutputs(command string, simpleOnly bool) ([]string, bool) {
	if !strings.Contains(command, ">") {
		return nil, true
	}
	if len(command) > 64<<10 {
		return nil, false
	}
	tree, err := syntax.NewParser(syntax.Variant(syntax.LangPOSIX)).Parse(strings.NewReader(command), "")
	if err != nil {
		return nil, false
	}
	if simpleOnly {
		if len(tree.Stmts) != 1 {
			return nil, false
		}
		if _, simple := tree.Stmts[0].Cmd.(*syntax.CallExpr); !simple {
			return nil, false
		}
	}
	var paths []string
	valid := true
	syntax.Walk(tree, func(node syntax.Node) bool {
		if node == nil || !valid {
			return false
		}
		redirect, ok := node.(*syntax.Redirect)
		if !ok {
			return true
		}
		switch redirect.Op {
		case syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.RdrInOut:
			name := redirect.Word.Lit()
			if name == "" {
				valid = false
				return false
			}
			if name == "/dev/null" {
				return true
			}
			if !filepath.IsAbs(name) {
				name = filepath.Join(e.project, name)
			}
			paths = append(paths, filepath.Clean(name))
		}
		return true
	})
	return paths, valid
}

func (e *Executor) shellOutputs(_ context.Context, calls []tool.Call, simpleOnly bool) ([]shellOutput, error) {
	plans := make([]shellOutput, len(calls))
	for i, c := range calls {
		if c.Name != "execute_command" {
			continue
		}
		_, in, err := e.parsedCall(c)
		if err != nil {
			continue
		}
		paths, ok := e.literalOutputs(in.Command, simpleOnly)
		if ok {
			plans[i].Paths = paths
		} else if !simpleOnly {
			plans[i].Unknown = true
		}
	}
	return plans, nil
}
