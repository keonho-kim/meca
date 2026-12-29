#!/bin/sh
# Purpose: Own a private X11 display for native image reads and Unicode text copy checks.
# Pattern: Joined fixture processes with bounded readiness and signal cleanup.
# Usage: The Linux integration container runs this script with read-only inputs under /case.
# Related: scripts/test/integration_linux.py, internal/tui/clipboard/integration_test.go.
set -eu
export HOME=/tmp/meca-home DISPLAY=:99 MECA_CLIPBOARD_FIXTURE=/case/fixture.png
mkdir -m 700 "$HOME"
selection_pid=
display_pid=
cleanup() {
    if [ -n "$selection_pid" ]; then
        kill "$selection_pid" 2>/dev/null || true
        wait "$selection_pid" 2>/dev/null || true
    fi
    if [ -n "$display_pid" ]; then
        kill "$display_pid" 2>/dev/null || true
        wait "$display_pid" 2>/dev/null || true
    fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP
Xvfb "$DISPLAY" -screen 0 1024x768x24 -nolisten tcp > /tmp/xvfb.log 2>&1 &
display_pid=$!
ready=0
for attempt in 1 2 3 4 5 6 7 8 9 10; do
    if xdpyinfo >/dev/null 2>&1; then ready=1; break; fi
    sleep 0.1
done
[ "$ready" = 1 ] || { cat /tmp/xvfb.log; exit 1; }
xclip -selection clipboard -t image/png -i /case/fixture.png -quiet > /tmp/xclip.log 2>&1 &
selection_pid=$!
ready=0
for attempt in 1 2 3 4 5 6 7 8 9 10; do
    if xclip -selection clipboard -o -t TARGETS 2>/dev/null | grep -q image/png; then ready=1; break; fi
    sleep 0.1
done
[ "$ready" = 1 ] || { cat /tmp/xclip.log; exit 1; }
/case/clipboard.test -test.v -test.timeout=60s \
    -test.run '^TestFixture((Native|WSL)Clipboard|TextCopy)$'
