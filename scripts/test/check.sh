#!/bin/sh
# Purpose: Run one feature, shared Go checks or the embedded browser suite from a checkout.
# Pattern: Test selection over native Go, Bun and Playwright entry points.
# Usage: sh scripts/test/check.sh [unit|feature|scripts|race|web|browser [feature|all]|coverage [options]].
# Related: .github/workflows/contracts.yml, webui/playwright.config.ts, docs/development.md.
set -eu
cd "$(dirname "$0")/../.."

print_check_usage() {
    echo 'usage: check.sh [unit|deadcode|agent|tools|provider|server|storage|tui|config|scripts|race|web|browser [feature|all]|coverage [options]]' >&2
    exit 2
}

profile=${1:-unit}
if [ "$#" -gt 1 ] && [ "$profile" != browser ] && [ "$profile" != coverage ]; then print_check_usage; fi
if [ "$profile" != scripts ]; then
    target="$(go env GOOS)_$(go env GOARCH)"
    (unset GOOS GOARCH; go -C devtools run ./cmd/tsbundle -target "$target")
fi
case "$profile" in
    unit) exec go test -short -tags=godbus_no_tcp,server ./... ;;
    coverage) shift; exec python3 -B scripts/test/coverage_report.py "$@" ;;
    deadcode)
        # Run the native analyzer even when Go loads a different release target.
        analyzer=$(unset GOOS GOARCH; go tool -modfile=devtools/go.mod -n deadcode)
        export CGO_ENABLED=0
        check_reachability() {
            findings=$("$analyzer" "$@")
            if [ -n "$findings" ]; then
                printf '%s\n' "$findings" >&2
                exit 1
            fi
        }
        echo "Checking MECA reachability for $(go env GOOS)/$(go env GOARCH)"
        check_reachability -tags=godbus_no_tcp ./cmd/meca
        echo "Checking product packages including test executables"
        check_reachability -tags=godbus_no_tcp -test ./...
        echo "Checking the separate development tools module"
        (cd devtools && check_reachability -test ./...)
        exit 0
        ;;
    agent)
        set -- ./internal/agent/... ./internal/processmemory ./internal/skills/... \
            ./internal/commands/agentrequest ./internal/commands/teamrequest ./internal/commands/develop
        ;;
    tools) set -- ./internal/runtime/surface ./internal/mcp ./internal/tools/... ./internal/policy ./internal/fileview ./internal/media/... ;;
    provider) set -- ./internal/provider/... ./internal/host ./internal/redaction/... ;;
    server) set -- ./internal/commands/server/... ./internal/serverapi/... ./internal/httpencoding ;;
    storage) set -- ./internal/storage/... ;;
    tui) set -- ./internal/tui/... ./internal/locale ./internal/commands ./internal/searchmatch ;;
    config) set -- ./internal/config/... ./internal/commands/install ./internal/commands/upgrade ;;
    scripts)
        python3 -B scripts/test/documentation.py
        exec python3 -B -m unittest discover -s scripts/test -p '*_test.py'
        ;;
    race)
        exec go test -race -short -tags=godbus_no_tcp,server -timeout=5m \
            ./internal/host ./internal/provider/external ./internal/provider/httpclient \
            ./internal/provider/transport ./internal/provider/discovery \
            ./internal/tools/external ./internal/tools/routing ./internal/tools/team ./internal/tools/workspacegate ./internal/mcp \
            ./internal/runtime/surface ./internal/tools/desktop ./internal/tools/browser ./internal/tools/browser/chromium \
            ./internal/commands/server ./internal/serverapi ./internal/agent/run \
            ./internal/commands/teamrequest ./internal/commands/develop \
            ./internal/tui/viewport ./internal/tui/clipboard
        ;;
    web)
        sh scripts/build-ui.sh
        exec bun run --cwd webui test:built
        ;;
    browser)
        [ "$#" -le 2 ] || print_check_usage
        case "${2:-smoke}" in
            smoke) exec bun run --cwd webui test:e2e:smoke ;;
            all) exec bun run --cwd webui test:e2e ;;
            *[!a-z]*) print_check_usage ;;
        esac
        [ -d "webui/e2e/$2" ] || print_check_usage
        exec bun run --cwd webui test:e2e "e2e/$2/"
        ;;
    *) print_check_usage ;;
esac
exec go test -short -tags=godbus_no_tcp "$@"
