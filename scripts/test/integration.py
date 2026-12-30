#!/usr/bin/env python3
# Purpose: Reproduce native browser, isolated Linux and embedded UI acceptance checks.
# Pattern: Verification composition root with scoped resources and signal cleanup.
# Usage: python3 scripts/test/integration.py all|native|linux|ui.
# Related: scripts/test/integration_process.py, scripts/test/integration_linux.py, .github/workflows/integration.yml.
import argparse
from contextlib import ExitStack
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True

from integration_linux import linux
from integration_process import Commands, Interrupted


def native(commands):
    home = commands.directory / "native-home"
    home.mkdir(mode=0o700)
    runtime = commands.compile("runtime", "./internal/tools/browser/runtime")
    descriptor = commands.directory / "browser.json"
    commands.tests(runtime, ["TestNativeRuntime"], {
        "HOME": str(home), "MECA_BROWSER_RUNTIME_STATE": str(commands.directory / "runtime"),
        "MECA_BROWSER_RUNTIME_DESCRIPTOR": str(descriptor),
    })
    paths = json.loads(descriptor.read_text())
    for path in (paths["Agent"], paths["Browser"]):
        if not Path(path).is_file() or not Path(path).resolve().is_relative_to(commands.directory.resolve()):
            raise ValueError("Runtime descriptor escaped its test directory")
    browser = commands.compile("browser", "./internal/tools/browser")
    commands.tests(browser, [
        "TestNativeBrowserCaptureLimit", "TestNativeBrowserLifetime",
        "TestNativeBrowser", "TestNativeGroup", "TestNativeWebFetch",
    ], {
        "HOME": str(home), "MECA_BROWSER_NATIVE_AGENT": paths["Agent"], "MECA_BROWSER_EXECUTABLE": paths["Browser"],
        "MECA_TEST_NATIVE_WEBFETCH": "1",
    })


def ui(commands):
    commands.run(["sh", "scripts/build-ui.sh"], timeout=600)
    if sys.platform == "linux" and os.environ.get("GITHUB_ACTIONS") == "true":
        commands.run(["bun", "run", "--cwd", "webui", "playwright", "install-deps", "chromium"], timeout=300)
    # Browser provisioning and the scenario share one supervised process group.
    output = commands.run([
        "bun", "run", "--cwd", "webui", "test:e2e", "--project=chromium",
        "--grep", "@external-host",
        "--output", commands.directory / "ui-results",
    ], timeout=600)
    if "1 passed" not in output or "skipped" in output:
        raise RuntimeError("The required embedded-UI host scenario did not run")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("profile", choices=["all", "native", "linux", "ui"])
    args = parser.parse_args()
    if os.name != "posix":
        parser.error("Integration resource supervision requires macOS or Linux")
    interrupted = False

    def interrupt(number, _frame):
        nonlocal interrupted
        if not interrupted:
            interrupted = True
            raise Interrupted(number)

    for number in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
        signal.signal(number, interrupt)
    try:
        with ExitStack() as resources:
            directory = Path(resources.enter_context(tempfile.TemporaryDirectory(prefix="meca-integration-")))
            print("Integration scratch:", directory, flush=True)
            commands = Commands(Path(__file__).resolve().parents[2], directory)
            try:
                if args.profile in ("all", "native"):
                    native(commands)
                if args.profile in ("all", "linux"):
                    linux(commands, resources)
                if args.profile in ("all", "ui"):
                    ui(commands)
            finally:
                for number in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
                    signal.signal(number, signal.SIG_IGN)
        return 0
    except Interrupted as error:
        print("Integration interrupted; owned resources cleaned", file=sys.stderr)
        return 128 + error.number
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        print(error, file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
