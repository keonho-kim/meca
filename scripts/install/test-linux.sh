#!/bin/sh
# Purpose: Require real Linux mount and non-root permission coverage for uninstall.
# Pattern: Isolated executable integration runner using disposable containers.
# Usage: sh scripts/install/test-linux.sh from a host with Docker.
# Related: internal/commands/install/uninstall_linux_test.go, .github/workflows/integration.yml.
set -eu

meca_install_test_root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd -P)
meca_install_test_dir=$(mktemp -d "${TMPDIR:-/tmp}/meca-install-tests.XXXXXXXX")
cleanup() {
    meca_install_test_status=$?
    trap - EXIT INT TERM HUP
    if [ -s "$meca_install_test_dir/container.cid" ]; then
        meca_install_container=$(cat "$meca_install_test_dir/container.cid")
        if meca_install_container_live=$(docker container ls -aq --filter "id=$meca_install_container"); then
            if [ -n "$meca_install_container_live" ]; then
                docker rm -f "$meca_install_container" || meca_install_test_status=1
            fi
        else
            meca_install_test_status=1
        fi
    fi
    rm -rf -- "$meca_install_test_dir" || meca_install_test_status=1
    exit "$meca_install_test_status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP
meca_install_test_arch=$(docker version --format '{{.Server.Arch}}')
meca_install_test_image=debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c
cd -- "$meca_install_test_root"
GOOS=linux GOARCH="$meca_install_test_arch" CGO_ENABLED=0 go test -c -tags=godbus_no_tcp \
    -o "$meca_install_test_dir/install.test" ./internal/commands/install
chmod 0755 "$meca_install_test_dir/install.test"

run_uninstall_cases() {
    meca_uninstall_cases=$1
    shift
    rm -f -- "$meca_install_test_dir/container.cid"
    if ! docker run --rm --cidfile "$meca_install_test_dir/container.cid" --network none --read-only --cap-drop ALL \
        --security-opt no-new-privileges --tmpfs /tmp:rw,exec,mode=1777 \
        --mount "type=bind,src=$meca_install_test_dir/install.test,dst=/install.test,readonly" \
        "$@" "$meca_install_test_image" /install.test -test.run "$meca_uninstall_cases" -test.v \
        > "$meca_install_test_dir/result.log" 2>&1; then
        cat "$meca_install_test_dir/result.log" >&2
        return 1
    fi
    cat "$meca_install_test_dir/result.log"
    if ! grep -q '^--- PASS: TestUninstall' "$meca_install_test_dir/result.log" || \
        grep -Eq '^[[:space:]]*--- SKIP:' "$meca_install_test_dir/result.log"; then
        printf 'Required uninstall tests did not run: %s\n' "$meca_uninstall_cases" >&2
        return 1
    fi
}

# Docker AppArmor profiles can deny tmpfs mounts even with SYS_ADMIN.
# This exception applies only to the disposable mount-test container.
run_uninstall_cases '^TestUninstall(MountedStateAllowsReinstall|NestedMountRecovery|ReadOnlyStateRecovery)$' \
    --user 0:0 --cap-add SYS_ADMIN --security-opt apparmor=unconfined
run_uninstall_cases '^TestUninstallPermissionRecovery$' --user 1000:1000
