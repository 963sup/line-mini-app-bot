"""Exercise adaptive evidence against actual Git changes and recorded commands."""
import argparse
import contextlib
import io
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

SCRIPTS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SCRIPTS / "check"))
import adaptive


class AdaptiveEvidence(unittest.TestCase):
    def test_worktree_commit_corruption_and_failure(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            for directory in ("tooling", "check"):
                shutil.copytree(SCRIPTS / directory, root / "scripts" / directory)
            (root / ".gitignore").write_text(".artifacts/\n__pycache__/\n")
            (root / "scripts/check/verify.sh").write_text("exit 0\n")
            (root / "docs").mkdir()
            (root / "docs/test.md").write_text("baseline\n")
            pnpm = root / "pnpm"
            pnpm.write_text('#!/bin/sh\ntest "$1" = docs:check\n')
            pnpm.chmod(0o755)

            def git(*args):
                subprocess.run(["git", "-C", root, *args], check=True, capture_output=True)

            def run(full=False):
                log = io.StringIO()
                with contextlib.redirect_stdout(log):
                    adaptive.verify(argparse.Namespace(full=full, dry_run=False))
                return log.getvalue().splitlines()[-1].split(":")[0]

            git("init", "-q")
            git("add", ".")
            def commit():
                git("-c", "user.name=Fixture", "-c", "user.email=fixture@localhost",
                    "commit", "-qam", "fixture")
            commit()
            with contextlib.chdir(root), patch.object(adaptive, "ROOT", root), \
                    patch.object(adaptive, "runtime", return_value="fixture"), \
                    patch.dict(os.environ, {"PATH": str(root) + os.pathsep + os.environ["PATH"],
                                           "CHECK_RETRY_REASON": "fixture",
                                           "CHECK_RETRY_CHANGED_CONDITION": "restore evidence",
                                           "CHECK_RETRY_EXPECTED_OBSERVATION": "pass"}):
                self.assertEqual(run(), "full")
                baseline, = (root / ".artifacts/checks").iterdir()
                sha = subprocess.check_output(["git", "rev-parse", "HEAD"], text=True).strip()
                self.assertIsNotNone(adaptive.evidence(baseline, hosted_sha=sha))
                self.assertIsNone(adaptive.evidence(baseline, hosted_sha="wrong"))
                self.assertEqual(run(), "reuse")
                catalog = root / "scripts/tooling/context_catalog.py"
                catalog.write_text(catalog.read_text() + "\n")
                self.assertEqual(run(), "reuse")
                (root / "docs/test.md").write_text("edited\n")
                self.assertEqual(run(), "affected")
                commit()
                self.assertEqual(run(), "reuse")
                for attempt in (root / ".artifacts/checks").iterdir():
                    if "docs:check" in (attempt / "command").read_text():
                        (attempt / "output.log").write_text("corrupt")
                self.assertEqual(run(), "affected")
                self.assertEqual(run(full=True), "full")
                (root / "scripts/check/verify.sh").write_text("exit 1\n")
                with self.assertRaises(subprocess.CalledProcessError):
                    run()
                (root / "scripts/check/verify.sh").write_text("exit 0\n")
                self.assertEqual(run(), "full")


if __name__ == "__main__":
    unittest.main()
