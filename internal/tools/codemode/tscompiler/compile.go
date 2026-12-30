// Purpose: Run one bounded, cancellable TypeScript check and emit before VM admission.
// Pattern: Private process adapter with one in-flight compiler per MECA process.
// Usage: codemode passes the current type declarations and model source over stdin.
// Related: devtools/cmd/tsbundle/worker.go, internal/tools/codemode/tscompiler/install.go, internal/processmemory/resident.go.
package tscompiler

//go:generate go -C ../../../../devtools run ./cmd/tsbundle

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/codemode/tscompiler/wire"
	"google.golang.org/protobuf/proto"
)

// Prepare checks the actual bundled compiler before installation commits.
func Prepare(ctx context.Context, home string) error {
	path, err := compiler.Resolve(ctx, home)
	if err != nil {
		return err
	}
	result, err := run(ctx, path, "return 1", "type MecaTools={};type ToolPaths={};")
	if err != nil {
		return err
	}
	if result.Js == "" {
		return fault.Errorf(diag.CompilerExecution, result.Message)
	}
	return nil
}

var slot = make(chan struct{}, 1)

func Compile(ctx context.Context, code, types string) (*wire.Result, error) {
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	path, err := compiler.ResolveUser(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fault.Errorf(diag.CompilerInstall, err)
	}
	return run(ctx, path, code, types)
}

func run(ctx context.Context, path, code, types string) (*wire.Result, error) {
	input, err := proto.Marshal(&wire.Request{Code: code, Types: types})
	if err != nil {
		return nil, err
	}
	child, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	cmd := exec.CommandContext(child, path)
	cmd.Dir = filepath.Dir(path)
	cmd.Env = []string{"GOMAXPROCS=1", "GOGC=200", "GOMEMLIMIT=64MiB", "GOTRACEBACK=none"}
	cmd.Stdin = bytes.NewReader(input)
	var output bytes.Buffer
	cmd.Stdout = &output
	if err = cmd.Start(); err == nil {
		// A cold launch can include OS image checks, especially on Windows.
		// Start the compiler watchdog only once the process exists.
		deadline := time.AfterFunc(10*time.Second, func() { cancel(context.DeadlineExceeded) })
		release := processmemory.Track(cmd.Process)
		err = cmd.Wait()
		deadline.Stop()
		release()
	}
	if err != nil {
		if child.Err() != nil {
			return nil, context.Cause(child)
		}
		return nil, fault.Errorf(diag.CompilerExecution, err)
	}
	if output.Len() == 0 {
		return nil, fault.Errorf(diag.CompilerExecution, io.ErrUnexpectedEOF)
	}
	result := new(wire.Result)
	if err = proto.Unmarshal(output.Bytes(), result); err != nil {
		return nil, fault.Errorf(diag.CompilerExecution, err)
	}
	return result, nil
}
