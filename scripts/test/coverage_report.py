#!/usr/bin/env python3
# Purpose: Measure Go behavior across package boundaries, CLI processes and optional browser sessions.
# Pattern: Merge Go coverage counters once per source block and report separate denominators.
# Usage: python3 scripts/test/coverage_report.py [--native] [--web] [--output FILE].
# Related: scripts/test/check.sh, cmd/meca/executable_test.go, webui/e2e/prepare.ts.
import argparse
import os
from pathlib import Path
import re
import subprocess
import tempfile
from collections import defaultdict

ROOT = Path(__file__).resolve().parents[2]
GO = ["-cover", "-tags=godbus_no_tcp", "-covermode=atomic", "-coverpkg=./cmd/...,./internal/..."]
MODULE = "github.com/keonho-kim/meca/"
GENERATED = re.compile(rb"^// Code generated .*DO NOT EDIT\.\s*$", re.MULTILINE)


def run(args, env):
    subprocess.run(args, env=env, cwd=ROOT, check=True)


def group(path):
    if not path.startswith(("internal/", "cmd/")):
        return "other"
    with (ROOT / path).open("rb") as src:
        if GENERATED.search(src.read(2048)):
            return "generated"
    if Path(path).parent.name in {"catalogtest", "credentialtest", "hosttest", "modeltest", "sqlitetest", "testfs"}:
        return "test support"
    return "product"


def report(profile, output):
    # A package may be linked into many binaries. Count its statements only once.
    blocks = {}
    with profile.open() as src:
        next(src)
        for line in src:
            key, statements, hits = line.split()
            covered = int(hits) > 0
            if key in blocks:
                n, previous = blocks[key]
                if int(statements) != n:
                    raise ValueError(f"Mixed source revisions for {key}")
                covered |= previous
            blocks[key] = int(statements), covered
    categories, totals, packages = {}, defaultdict(int), defaultdict(int)
    for key, (n, covered) in blocks.items():
        path = key.rsplit(":", 1)[0].removeprefix(MODULE)
        if path not in categories:
            categories[path] = group(path)
        kind = categories[path]
        for label in (kind, "all instrumented"):
            totals[label, "statements"] += n
            totals[label, "covered"] += n * covered
        if kind == "product" and not covered:
            packages[str(Path(path).parent)] += n
    if not totals["product", "statements"]:
        raise ValueError("No product coverage was recorded")
    print("\nGo statement coverage")
    for label in ("product", "generated", "test support", "other", "all instrumented"):
        n, hit = totals[label, "statements"], totals[label, "covered"]
        if n:
            print(f"{label:18} {hit:6}/{n:<6} {100 * hit / n:6.2f}%")
    print("\nLargest untested areas by missed statements")
    for name in sorted(packages, key=packages.get, reverse=True)[:15]:
        print(f"{packages[name]:6}  {name}")
    if output:
        # Write a binary hit map for go tool cover, retaining generated and support code.
        with output.open("x") as dst:
            dst.write("mode: set\n")
            for key, (n, covered) in sorted(blocks.items()):
                dst.write(f"{key} {n} {int(covered)}\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--native", action="store_true", help="Use explicitly supplied headless browser executables")
    parser.add_argument("--web", action="store_true", help="Measure embedded WebUI server behavior with Playwright")
    parser.add_argument("--output", type=Path, help="Create a new go tool cover profile")
    args = parser.parse_args()
    if args.output and args.output.exists():
        parser.error("Choose a new profile path")
    env = dict(os.environ)
    agent = env.pop("MECA_BROWSER_NATIVE_AGENT", "")
    chrome = env.pop("MECA_BROWSER_EXECUTABLE", "")
    for key in ("MECA_TEST_NATIVE_WEBFETCH", "MECA_TEST_DESKTOP", "MECA_BROWSER_RUNTIME_STATE",
                "MECA_TEST_RELEASE_DIR", "MECA_TEST_RELEASE_ARCHIVE", "MECA_UI_DESCRIPTOR"):
        env.pop(key, None)
    if args.native and not all(Path(p).is_absolute() and Path(p).is_file() for p in (agent, chrome)):
        parser.error("Set MECA_BROWSER_NATIVE_AGENT and MECA_BROWSER_EXECUTABLE to local executables")
    with tempfile.TemporaryDirectory(prefix="meca-cover-") as scratch:
        work = Path(scratch).resolve()
        counters = work / "counters"
        counters.mkdir()
        test = ["go", "test", "-count=1", *GO]
        collect = ["-args", "-test.gocoverdir=" + str(counters)]
        run([*test, "./...", *collect], dict(env, MECA_TEST_COVERAGE=str(counters)))
        if args.native:
            home = work / "native"
            home.mkdir()
            browser = work / ("browser.exe" if os.name == "nt" else "browser")
            run(["go", "test", "-covermode=atomic", "-tags=godbus_no_tcp", "-coverpkg=./internal/...", "-c", "-o", browser, "./internal/tools/browser"], env)
            run([browser, "-test.run=^TestNative", "-test.timeout=5m", collect[-1]],
                dict(env, MECA_BROWSER_NATIVE_AGENT=agent, MECA_BROWSER_EXECUTABLE=chrome,
                     MECA_TEST_NATIVE_WEBFETCH="1", HOME=str(home), USERPROFILE=str(home)))
        if args.web:
            run(["bun", "run", "--cwd", "webui", "test:e2e", "--workers=3", "--output=" + str(work / "web")],
                dict(env, MECA_TEST_COVERAGE=str(counters)))
        profile = work / "summary.cover"
        run(["go", "tool", "covdata", "textfmt", "-i=" + str(counters), "-o", profile], env)
        report(profile, args.output)


if __name__ == "__main__":
    main()
