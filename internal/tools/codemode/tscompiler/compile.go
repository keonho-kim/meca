// Purpose: Run one bounded, cancellable TypeScript check and emit before VM admission.
// Pattern: Private process adapter with one in-flight compiler per MECA process.
// Usage: codemode passes the current type declarations and model source over stdin.
// Related: devtools/cmd/tsbundle/worker.go, internal/tools/codemode/tscompiler/install.go, internal/processmemory/resident.go.
package tscompiler

//go:generate go -C ../../../../devtools run ./cmd/tsbundle

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
)

type Result struct {
	JS, Message, Tool, Missing string
	Syntax                     bool
	Line, Column               int
}

var slot = make(chan struct{}, 1)

func Compile(ctx context.Context, code, types string) (Result, error) {
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	path, err := resolve(ctx)
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if err != nil {
		return Result{}, fault.Errorf(diag.CompilerInstall, err)
	}
	input, err := json.Marshal(struct{ Code, Types string }{code, types})
	if err != nil {
		return Result{}, err
	}
	child, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(child, path)
	cmd.Dir = filepath.Dir(path)
	cmd.Env = []string{"GOMAXPROCS=1", "GOMEMLIMIT=64MiB", "GOTRACEBACK=none"}
	cmd.Stdin = bytes.NewReader(input)
	var output bytes.Buffer
	cmd.Stdout = &output
	if err = cmd.Start(); err == nil {
		release := processmemory.Track(cmd.Process)
		err = cmd.Wait()
		release()
	}
	if err != nil {
		if child.Err() != nil {
			return Result{}, child.Err()
		}
		return Result{}, fault.Errorf(diag.CompilerExecution, err)
	}
	var result Result
	if err = json.Unmarshal(output.Bytes(), &result); err != nil {
		return Result{}, fault.Errorf(diag.CompilerExecution, err)
	}
	return result, nil
}
