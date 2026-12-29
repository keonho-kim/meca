// Purpose: Isolate synchronous macOS pasteboard calls in the current executable with bounded IPC.
// Pattern: Private executable worker and owned cancellable subprocess.
// Usage: main dispatches RunWorker before startup. The macOS TUI sends text over stdin.
// Related: cmd/meca/main.go, internal/tui/clipboard/reader.go, internal/tui/clipboard/process.go.
package clipboard

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

const workerArgument = "__meca_clipboard__"
const (
	workerEmpty  = 20
	workerLimit  = 21
	workerFailed = 22
)

// RunWorker handles only the private child invocation and must precede normal initialization.
func RunWorker(args []string) (bool, int) {
	if len(args) < 2 || args[1] != workerArgument {
		return false, 0
	}
	if len(args) != 3 && len(args) != 4 {
		return true, workerFailed
	}
	parent, err := strconv.Atoi(args[2])
	if err != nil || parent != os.Getppid() || !LocalDesktop() {
		return true, workerFailed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if len(args) == 4 {
		if args[3] != "copy" || runtime.GOOS != "darwin" || !LocalPaste() {
			return true, workerFailed
		}
		return true, copyFromInput(ctx)
	}
	value, err := nativeSelection(ctx)
	if err != nil {
		status := byte(workerFailed)
		if errors.Is(err, errNoData) {
			status = workerEmpty
		}
		if errors.Is(err, errImageLimit) {
			status = workerLimit
		}
		var header [9]byte
		header[0] = status
		if _, err = os.Stdout.Write(header[:]); err != nil {
			return true, workerFailed
		}
		return true, 0
	}
	if err = writeFrame(os.Stdout, value); err != nil {
		return true, workerFailed
	}
	return true, 0
}

func clipboardWorker(ctx context.Context, exe string) *exec.Cmd {
	return exec.CommandContext(ctx, exe, workerArgument, strconv.Itoa(os.Getpid()))
}

func readNativeWorker(ctx context.Context) (imageSnapshot, error) {
	executable, err := os.Executable()
	if err != nil {
		return imageSnapshot{}, err
	}
	cmd := clipboardWorker(ctx, executable)
	return readProcess(ctx, cmd)
}

func writeFrame(out io.Writer, value imageSnapshot) error {
	data := value.Data
	var header [9]byte
	if value.FileURL != "" {
		header[0] = 1
		data = []byte(value.FileURL)
	}
	binary.BigEndian.PutUint64(header[1:], uint64(len(data)))
	if _, err := out.Write(header[:]); err != nil {
		return err
	}
	_, err := out.Write(data)
	return err
}
