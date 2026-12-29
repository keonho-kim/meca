// Purpose: Run one bounded helper invocation without inheriting user browser automation configuration.
// Pattern: Native process boundary with composed capture buffers, joined cancellation and output ceilings.
// Usage: Session serializes calls and owns the helper's daemon socket directory.
// Related: internal/tools/browser/session.go, internal/tools/browser/runtime/install.go.
package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"time"
	"unicode/utf8"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/tools/browser/runtime"
)

const maxCapture = 4 << 20

type captured struct {
	data   json.RawMessage
	memory *processmemory.PayloadLease
}

func (c *captured) Close() {
	if c.memory != nil {
		c.memory.Close()
		c.memory = nil
	}
	c.data = nil
}

type response struct {
	Index   *int
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   string          `json:"error"`
}

func (s *Session) invoke(ctx context.Context, args ...string) (out captured, err error) {
	limit := 32 << 10
	if len(args) > 0 && (args[0] == "snapshot" || args[0] == "errors" || len(args) > 1 && args[0] == "get" && args[1] == "text") {
		limit = maxCapture
	}
	return s.capture(ctx, nil, limit, false, args...)
}

func (s *Session) capture(ctx context.Context, input []byte, captureLimit int, urlLast bool, args ...string) (out captured, err error) {
	memory := processmemory.NewPayloadLease()
	defer func() {
		if err != nil {
			memory.Close()
		}
	}()
	// Shutdown must remain available even when observation admission is exhausted.
	if len(args) == 0 || args[0] != "close" {
		if err := memory.Resize(captureLimit * 3); err != nil {
			return captured{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	all := []string{"--json", "--no-webmcp", "--pin-tab", "--config", s.config, "--session", s.name}
	if s.member.owner == nil {
		all = append(all, "--executable-path", s.paths.Browser)
	} else if len(args) == 0 || args[0] != "close" {
		all = append(all, "--cdp", s.member.owner.endpoint)
	}
	if s.base != "" {
		all = append(all, "--idle-timeout", "5m")
	}
	all = append(all, args...)
	command := exec.CommandContext(ctx, s.paths.Agent, all...)
	command.Dir = s.work
	if s.env == nil {
		s.env = environment(s.sockets)
	}
	command.Env = s.env
	if input != nil {
		command.Stdin = bytes.NewReader(input)
	}
	command.WaitDelay = 2 * time.Second
	output := &surface.Output{Limit: captureLimit}
	stderr := &surface.Output{Limit: 8192}
	command.Stdout, command.Stderr = output, stderr
	err = command.Run()
	s.helperStarted = s.helperStarted || command.Process != nil
	if output.Limited || stderr.Limited {
		return captured{}, fault.Errorf(diag.BrowserLimit)
	}
	if ctx.Err() != nil {
		return captured{}, ctx.Err()
	}
	var result response
	var address string
	var parseErr error
	if input == nil {
		result, parseErr = parseResponse(output.Bytes())
	} else {
		result, address, parseErr = parseBatch(output.Bytes(), urlLast)
		if address != "" {
			s.setAddress(s.visibleURL(address))
		}
	}
	if parseErr != nil {
		if err != nil {
			if dependency := runtime.MissingLibrary(stderr.Bytes()); dependency != nil {
				return captured{}, dependency
			}
			return captured{}, fault.Errorf(diag.BrowserProcessFailed, boundedError(s.redact(err.Error())))
		}
		return captured{}, parseErr
	}
	if err != nil || !result.Success {
		message := result.Error
		if s.member.owner != nil {
			message = strings.ReplaceAll(message, s.member.owner.endpoint, "[private browser]")
		}
		if dependency := runtime.MissingLibrary([]byte(message)); dependency != nil {
			return captured{}, dependency
		}
		if message == "" {
			message = diag.Text(diag.BrowserHelperExited)
		}
		return captured{}, fault.Errorf(diag.BrowserFailed, boundedError(s.redact(message)))
	}
	return captured{data: result.Data, memory: memory}, nil
}
func environment(sockets string) []string {
	allowed := map[string]bool{"HOME": true, "PATH": true, "LANG": true, "LC_ALL": true, "TMPDIR": true, "DISPLAY": true, "WAYLAND_DISPLAY": true, "XDG_RUNTIME_DIR": true, "SSL_CERT_FILE": true, "SSL_CERT_DIR": true}
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if allowed[strings.ToUpper(key)] {
			env = append(env, entry)
		}
	}
	if goruntime.GOOS == "windows" {
		env = append(env, "TEMP="+sockets, "TMP="+sockets, "USERPROFILE="+sockets, "LOCALAPPDATA="+sockets, "APPDATA="+sockets)
	}
	return append(env, "AGENT_BROWSER_SOCKET_DIR="+sockets, "AGENT_BROWSER_DEFAULT_TIMEOUT=10000")
}

func boundedError(message string) string {
	if len(message) <= 2048 {
		return message
	}
	end := 2048
	for end > 0 && !utf8.RuneStart(message[end]) {
		end--
	}
	return message[:end]
}
