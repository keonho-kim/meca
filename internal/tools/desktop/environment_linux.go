// Purpose: Give Linux and WSL workers independent X11, D-Bus and accessibility sessions.
// Pattern: On-demand display with server-assigned number and private X authentication.
// Usage: Start before the project app. WSLg and the host session are never inherited.
// Related: internal/tools/desktop/environment.go, internal/tools/desktop/process_unix.go.
package desktop

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func (e *environment) prepare(ctx context.Context) error {
	if e.mode != "xvfb" {
		return fault.Errorf(diag.DesktopUnsupported)
	}
	// FamilyWild and an empty display number allow Xvfb to claim the first
	// free display atomically. The private cookie is never placed in argv.
	cookie := make([]byte, 16)
	if _, err := rand.Read(cookie); err != nil {
		return err
	}
	record := []byte{0xff, 0xff, 0, 0, 0, 0}
	for _, field := range [][]byte{[]byte("MIT-MAGIC-COOKIE-1"), cookie} {
		record = binary.BigEndian.AppendUint16(record, uint16(len(field)))
		record = append(record, field...)
	}
	auth := filepath.Join(e.dir, "Xauthority")
	if err := os.WriteFile(auth, record, 0600); err != nil {
		return err
	}
	e.env = append(e.env, "XAUTHORITY="+auth)
	display, err := e.ready(ctx, "Xvfb", "-displayfd", "1", "-nolisten", "tcp", "-auth", auth, "-screen", "0", "1280x800x24")
	if err != nil {
		return err
	}
	if _, err := strconv.ParseUint(display, 10, 16); err != nil {
		return fault.Errorf(diag.DesktopLinux)
	}
	e.env = append(e.env, "DISPLAY=:"+display)
	bus, err := e.ready(ctx, "dbus-daemon", "--session", "--nofork", "--print-address=1")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(bus, "unix:") {
		return fault.Errorf(diag.DesktopLinux)
	}
	e.env = append(e.env, "DBUS_SESSION_BUS_ADDRESS="+bus)
	if path, err := exec.LookPath("openbox"); err == nil {
		wm := exec.Command(path, "--sm-disable")
		wm.Env = e.env
		wm.Dir = e.dir
		return e.start(wm)
	}
	return nil
}

func (e *environment) ready(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = e.env
	cmd.Dir = e.dir
	r, w, err := os.Pipe()
	if err != nil {
		return "", err
	}
	defer r.Close()
	cmd.Stdout = w
	err = e.start(cmd)
	_ = w.Close()
	if err != nil {
		return "", errors.Join(fault.Errorf(diag.DesktopLinux), err)
	}
	if err = r.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return "", err
	}
	stop := context.AfterFunc(ctx, func() { _ = r.Close() })
	defer stop()
	line, err := bufio.NewReader(r).ReadSlice('\n')
	if err != nil {
		return "", errors.Join(ctx.Err(), fault.Errorf(diag.DesktopLinux))
	}
	return strings.TrimSpace(string(line)), nil
}
