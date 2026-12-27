#!/bin/sh
# Purpose: Verify executable dependencies and compile inputs respect the requested distribution.
# Pattern: Offline build-boundary gate.
# Usage: sh scripts/release/distributions.sh tui|server once per isolated adapter.
# Related: .github/workflows/contracts.yml, cmd/meca/execution_server.go, internal/serverapi/ui_disabled.go.
set -eu
case "${1:-}" in
    tui) meca_forbidden='meca/internal/(commands/server|serverapi|webui|desktop)(/|$)' ;;
    server) meca_forbidden='meca/internal/(tui|webui|desktop|commands/headless)(/|$)|github.com/gdamore/tcell|golang.design/x/clipboard' ;;
    *) printf 'usage: distributions.sh tui|server\n' >&2; exit 2 ;;
esac
meca_distribution_tags="godbus_no_tcp,$1"
meca_distribution_deps=$(go list -tags="$meca_distribution_tags" -deps ./cmd/meca)
if printf '%s\n' "$meca_distribution_deps" | grep -E "$meca_forbidden"; then
    printf 'Executable imports an adapter excluded from %s.\n' "$1" >&2
    exit 1
fi
if [ "$1" = server ]; then
    meca_api_sources=$(go list -tags="$meca_distribution_tags" -f '{{range .GoFiles}}{{println .}}{{end}}' ./internal/serverapi)
    if printf '%s\n' "$meca_api_sources" | grep -v '^ui_disabled.go$' | grep -E '^(ui_|browser_sessions.go$)'; then
        printf 'Server executable compiles browser-only implementation.\n' >&2
        exit 1
    fi
    if go build -tags=godbus_no_tcp,tui,server ./internal/distribution >/dev/null 2>&1; then
        printf 'Conflicting tui and server build tags were accepted.\n' >&2
        exit 1
    fi
fi
