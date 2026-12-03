"""Exercise retry recording via its normal shell entry point in an isolated Git tree."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import unittest

RUNNER = Path(__file__).resolve().parents[1] / "tooling" / "record_check.sh"


class CheckRetry(unittest.TestCase):
    def setUp(self):
        fixture = tempfile.TemporaryDirectory()
        self.addCleanup(fixture.cleanup)
        self.root = Path(fixture.name)
        subprocess.run(["git", "init", "-q"], cwd=self.root, check=True)
        (self.root / ".gitignore").write_text(".artifacts/\n")
        subprocess.run(["git", "add", ".gitignore"], cwd=self.root, check=True)
        subprocess.run(["git", "-c", "user.email=tests@example.org", "-c", "user.name=Tests",
                        "commit", "-qm", "test fixture"], cwd=self.root, check=True)
        self.checks = self.root / ".artifacts" / "checks"
        self.env = {k: v for k, v in os.environ.items() if not k.startswith("CHECK_RETRY_")}

    def record(self, script, **variables):
        return subprocess.run([RUNNER, "sh", "-c", script], cwd=self.root, capture_output=True,
                              env={**self.env, **variables}, text=True)

    def test_failed_attempt_requires_all_fields_and_keeps_its_original_evidence(self):
        command = 'echo invoked >> .artifacts/count; test -f .artifacts/ready'
        self.assertEqual(self.record(command).returncode, 1)
        first, = self.checks.iterdir()
        original = {p.name: p.read_bytes() for p in first.iterdir()}
        why = {"CHECK_RETRY_REASON": "The emulator was unreachable",
               "CHECK_RETRY_CHANGED_CONDITION": "Started the isolated emulator",
               "CHECK_RETRY_EXPECTED_OBSERVATION": "Readiness probe now succeeds"}
        for field in why:
            failed = self.record(command, **{k: v for k, v in why.items() if k != field})
            self.assertEqual(failed.returncode, 2)
            self.assertIn(field, failed.stderr)
        self.assertEqual((self.root / ".artifacts/count").read_text(), "invoked\n")
        (self.root / ".artifacts/ready").touch()
        self.assertEqual(self.record(command, **why).returncode, 0)
        successful, = [p for p in self.checks.iterdir() if p != first and (p / "result").exists()]
        retry = json.loads((successful / "retry.json").read_text())
        self.assertEqual((retry["first"], retry["previous"]), (first.name, first.name))
        self.assertEqual(retry["changed_condition"], why["CHECK_RETRY_CHANGED_CONDITION"])
        self.assertEqual(original, {p.name: p.read_bytes() for p in first.iterdir()})
        self.assertEqual(self.record(command).returncode, 0)

    def test_new_sources_have_an_independent_identity(self):
        self.assertEqual(self.record("exit 12").returncode, 12)
        (self.root / "new-source").write_text("revision")
        self.assertEqual(self.record("exit 12").returncode, 12)
        for attempt in self.checks.iterdir():
            self.assertIsNone(json.loads((attempt / "retry.json").read_text())["previous"])

    def test_drift_preserves_command_failure_and_exposes_evidence_directory(self):
        result = self.record('echo report > "$CHECK_EVIDENCE_DIR/report"; touch new-source; exit 23')
        self.assertEqual(result.returncode, 23)
        attempt, = self.checks.iterdir()
        self.assertEqual((attempt / "report").read_text(), "report\n")
        self.assertIn("sources=changed", (attempt / "result").read_text())
        self.assertIn("inputs changed", result.stderr)

    def test_racing_identical_commands_execute_once(self):
        command = "touch .artifacts/started; while test ! -f .artifacts/release; do sleep .01; done; exit 24"
        first = subprocess.Popen([RUNNER, "sh", "-c", command], cwd=self.root, env=self.env,
                                 stderr=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
        try:
            deadline = time.monotonic() + 10
            while not (self.root / ".artifacts/started").exists():
                if time.monotonic() > deadline:
                    self.fail("first attempt never started")
                time.sleep(.01)
            self.assertEqual(self.record(command).returncode, 75)
            self.assertEqual(self.record("true").returncode, 0)
        finally:
            (self.root / ".artifacts/release").touch()
            first.wait(timeout=10)
        self.assertEqual(first.returncode, 24)
        self.assertEqual(self.record(command).returncode, 2)


if __name__ == "__main__":
    unittest.main()
