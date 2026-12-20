# Purpose: Verify required-case gates and cancellation of real test-owned subprocesses.
# Pattern: Deterministic subprocess boundary regression tests.
# Usage: python3 -B -m unittest discover -s scripts/test -p '*_test.py'.
# Related: scripts/test/integration_process.py, scripts/test/integration_ownership_test.py.
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time
import unittest

from integration_process import require_passes, stop_process


class ProcessTests(unittest.TestCase):
    def test_required_cases_reject_skip_missing_and_failure(self):
        require_passes("--- PASS: TestOwned (0.01s)\n", ["TestOwned"])
        for text in ["PASS\n", "--- SKIP: TestOwned (0.00s)\n", "--- FAIL: TestOwned (0.00s)\n"]:
            with self.subTest(output=text), self.assertRaises(RuntimeError):
                require_passes(text, ["TestOwned"])

    def stop_child(self, ignore=False):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            ready, released = root / "ready", root / "released"
            code = (
                "import os,pathlib,signal,time\n"
                + ("signal.signal(signal.SIGINT, signal.SIG_IGN)\nsignal.signal(signal.SIGTERM, signal.SIG_IGN)\n" if ignore else
                   "signal.signal(signal.SIGINT, signal.default_int_handler)\n")
                + "try:\n pathlib.Path(" + repr(str(ready)) + ").write_text('ready')\n"
                " while True: time.sleep(0.01)\n"
                "finally:\n pathlib.Path(" + repr(str(released)) + ").write_text('closed')\n"
            )
            process = subprocess.Popen([sys.executable, "-c", code], start_new_session=True,
                                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            try:
                deadline = time.monotonic() + 5
                while not ready.exists():
                    if process.poll() is not None or time.monotonic() >= deadline:
                        self.fail("Child did not become ready")
                    time.sleep(0.01)
                stop_process(process, grace=0.05 if ignore else 3)
                self.assertIsNotNone(process.poll())
                if ignore:
                    self.assertEqual(process.returncode, -signal.SIGKILL)
                else:
                    self.assertEqual(released.read_text(), "closed")
            finally:
                if process.poll() is None:
                    os.killpg(process.pid, signal.SIGKILL)
                    process.wait()

    def test_stop_joins_the_child_before_returning(self):
        self.stop_child()

    def test_stop_force_terminates_an_unresponsive_child(self):
        self.stop_child(ignore=True)


if __name__ == "__main__":
    unittest.main()
