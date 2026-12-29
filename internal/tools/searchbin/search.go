// Purpose: Expose pinned project search executables only to MECA-owned processes.
// Pattern: Lazy runtime descriptors shared by all execution modes.
// Usage: Shell prepares a private PATH. Project and skill searches share the stream runner.
// Related: internal/nativeruntime/install.go, devtools/cmd/tsbundle/search.go.
package searchbin

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/nativeruntime"
	"github.com/keonho-kim/meca/internal/processmemory"
)

type executable struct {
	*nativeruntime.Binary
	pattern *regexp.Regexp
}

func command(b *nativeruntime.Binary) executable {
	prefix := ""
	if runtime.GOOS == "windows" {
		prefix = "(?i)"
	}
	return executable{b, regexp.MustCompile(prefix + `\b` + regexp.QuoteMeta(b.File) + `\b`)}
}

var ripgrep = command(&nativeruntime.Binary{Name: "ripgrep", File: "rg", Digest: rgDigest, Compressed: rgData})
var astGrep = command(&nativeruntime.Binary{Name: "ast-grep", File: "ast-grep", Digest: astDigest, Compressed: astData})
var commands = []executable{ripgrep, astGrep}

func IsSearch(name string) bool {
	for _, cmd := range commands {
		if strings.EqualFold(name, cmd.File+nativeruntime.Suffix) {
			return true
		}
	}
	return false
}

func Prune(state *os.Root) {
	for _, cmd := range commands {
		cmd.Prune(state)
	}
}

// Literal names are activation hints, never an authorization boundary.
func Shell(ctx context.Context, home, source, stdin string, env []string) ([]string, bool, error) {
	var dirs []string
	for _, item := range commands {
		if !item.pattern.MatchString(source) && !item.pattern.MatchString(stdin) {
			continue
		}
		if strings.ContainsRune(home, filepath.ListSeparator) {
			return nil, false, fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
		}
		path, err := item.Resolve(ctx, home)
		if err != nil {
			return nil, false, fault.Errorf(diag.SearchRuntime, err)
		}
		dirs = append(dirs, filepath.Dir(path))
	}
	if len(dirs) == 0 {
		return env, false, nil
	}
	for n, s := range env {
		if key, path, ok := strings.Cut(s, "="); ok && strings.EqualFold(key, "PATH") {
			dirs = append(dirs, filepath.SplitList(path)...)
			env[n] = "PATH=" + strings.Join(dirs, string(filepath.ListSeparator))
			return env, true, nil
		}
	}
	return append(env, "PATH="+strings.Join(dirs, string(filepath.ListSeparator))), true, nil
}

// Files emits only candidate names. The reader reopens matches under its
// own pinned roots and masks content before computing relevance.
func Files(ctx context.Context, home string, roots, terms []string, maxBytes int, visit func(string) error) error {
	path, err := ripgrep.Resolve(ctx, home)
	if err != nil {
		return fault.Errorf(diag.SearchRuntime, err)
	}
	args := []string{"--no-config", "--no-ignore", "--no-follow", "--no-mmap", "-j", "2", "-0", "-l", "-i", "-F", "-g", "*.md", "--max-filesize", strconv.Itoa(maxBytes)}
	for _, term := range terms {
		args = append(args, "-e", term)
	}
	args = append(args, "--")
	args = append(args, roots...)
	return stream(ctx, path, args, splitName, func(b []byte) error { return visit(string(b)) })
}

func splitName(b []byte, _ bool) (int, []byte, error) {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return i + 1, b[:i], nil
	}
	return 0, nil, nil
}

// Keep config discovery out of the workspace. Only absolute roots are supplied.
// Stop the producer when a caller has enough results, and always reap it.
func stream(ctx context.Context, path string, args []string, split bufio.SplitFunc, visit func([]byte) error) error {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(child, path, args...)
	cmd.Env = []string{}
	cmd.Dir = filepath.VolumeName(path) + string(filepath.Separator)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	release := processmemory.Track(cmd.Process)
	defer release()
	scan := bufio.NewScanner(pipe)
	scan.Buffer(nil, 1<<20)
	scan.Split(split)
	for scan.Scan() {
		if err = visit(scan.Bytes()); err != nil {
			break
		}
	}
	if err = errors.Join(err, scan.Err()); err != nil {
		cancel()
	}
	runErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	var exit *exec.ExitError
	if errors.As(runErr, &exit) && exit.ExitCode() == 1 {
		return nil
	}
	return runErr
}

var slots = make(chan struct{}, 2)

func Acquire(ctx context.Context) (func(), error) {
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
