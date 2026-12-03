"""Regression tests for checks that accept repository verification evidence."""
import io
import json
import os
import shutil
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from xml.etree import ElementTree

SCRIPTS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SCRIPTS / "check"))
from check_go_test_results import check_filtered, verify


class VerificationEvidence(unittest.TestCase):
    def test_pass_must_belong_to_requested_package(self):
        skipped = {"Action": "skip", "Package": "empty"}
        passed = {"Action": "pass", "Package": "tested", "Test": "TestExample"}
        events = [json.dumps(event) for event in (skipped, passed, {"Action": "pass", "Package": "tested"})]
        self.assertEqual(verify(events, ["tested", "empty"]), (2, 1))
        with self.assertRaisesRegex(ValueError, "passed_tests=0"):
            verify(events, ["empty"])

    def test_go_build_events_are_separate_from_test_results(self):
        events = [json.dumps({"Action": "build-output", "ImportPath": "dep", "Output": "warning"}),
                  json.dumps({"Action": "pass", "Package": "pkg", "Test": "TestExample"}),
                  json.dumps({"Action": "pass", "Package": "pkg"})]
        self.assertEqual(verify(events, ["pkg"]), (1, 1))
        events.append(json.dumps({"Action": "build-fail", "ImportPath": "dep"}))
        with self.assertRaisesRegex(ValueError, "dep: build-fail"):
            verify(events, ["pkg"])

    def test_filtered_acceptance_needs_a_named_pass(self):
        package_pass = {"Action": "pass", "Package": "pkg"}
        for missing in [[], [{"Test": "TestFoo", "Action": "skip"}]]:
            with self.assertRaisesRegex(ValueError, "no passed test"):
                check_filtered(map(json.dumps, [*missing, package_pass]), io.StringIO(), False)
        events = [json.dumps(event) + "\n" for event in [
            {"Action": "output", "Output": "observed\n"},
            {"Action": "pass", "Package": "pkg", "Test": "TestFoo"}, package_pass]]
        with self.assertRaisesRegex(ValueError, "TestFoo/missing"):
            check_filtered(events, io.StringIO(), True, "TestFoo/missing")
        for raw, expected in [(False, "observed\n"), (True, "".join(events))]:
            out = io.StringIO()
            check_filtered(events, out, raw)
            self.assertEqual(out.getvalue(), expected)

    def test_evidence_retains_failed_and_successful_attempts(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            subprocess.run(["git", "init", "-q", root], check=True)
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.org",
                            "commit", "--allow-empty", "-qm", "fixture"], cwd=root, check=True)
            (root / ".gitignore").write_text(".artifacts/\n")
            for status in (23, 0):
                result = subprocess.run([SCRIPTS / "tooling/record_check.sh", "sh", "-c",
                                         f"echo output; exit {status}"], cwd=root, capture_output=True)
                self.assertEqual(result.returncode, status)
            attempts = list((root / ".artifacts/checks").iterdir())
            self.assertEqual(len(attempts), 2)
            self.assertEqual({(p / "result").read_text() for p in attempts},
                             {"command=23\nlog=0\nsnapshot=0\nsources=unchanged\n", "command=0\nlog=0\nsnapshot=0\nsources=unchanged\n"})
            for attempt in attempts:
                self.assertEqual((attempt / "output.log").read_text(), "output\n")
                self.assertEqual((attempt / "sources-before.json").read_bytes(),
                                 (attempt / "sources-after.json").read_bytes())

            runner = SCRIPTS / "tooling/record_check.sh"
            for attempt in attempts:
                successful = (attempt / "result").read_text().startswith("command=0\n")
                check = [runner, "--check-evidence", attempt]
                self.assertEqual(subprocess.run(check, cwd=root, capture_output=True).returncode == 0, successful)
            (root / "new-input").write_text("changed since acceptance")
            for attempt in attempts:
                self.assertNotEqual(subprocess.run([runner, "--check-evidence", attempt],
                                                   cwd=root, capture_output=True).returncode, 0)

    def test_recording_finishes_when_runner_is_replaced_during_command(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            subprocess.run(["git", "init", "-q", root], check=True)
            (root / ".gitignore").write_text(".artifacts/\n")
            subprocess.run(["git", "add", ".gitignore"], cwd=root, check=True)
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.org",
                            "commit", "-qm", "fixture"], cwd=root, check=True)
            runner = root / "record_check.sh"
            shutil.copy2(SCRIPTS / "tooling/record_check.sh", runner)
            shutil.copy2(SCRIPTS / "tooling/repomix_snapshot.py", root)
            shutil.copy2(SCRIPTS / "tooling/check_retry.py", root)
            result = subprocess.run([runner, sys.executable, "-c",
                                     "from pathlib import Path; Path('record_check.sh').write_text(')')"],
                                    cwd=root, capture_output=True)
            self.assertNotEqual(result.returncode, 0, result.stderr)
            attempt, = (root / ".artifacts/checks").iterdir()
            self.assertIn("sources=changed", (attempt / "result").read_text())

    def test_public_failure_also_reports_worker_and_blocks_later_stages(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            script = root / "scripts/check/verify.sh"
            script.parent.mkdir(parents=True)
            shutil.copyfile(SCRIPTS / "check/verify.sh", script)
            subprocess.run(["git", "init", "-q", root], check=True)
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.org",
                            "commit", "--allow-empty", "-qm", "fixture"], cwd=root, check=True)
            sha = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True).strip()
            command = root / "pnpm"
            command.write_text('#!/bin/sh\necho "$*" >> calls\n'
                               'case "$*" in *"--audience public"*) exit 19;; esac\n')
            command.chmod(0o755)
            node = root / "node"
            node.write_text('#!/bin/sh\necho "$*" >> calls\necho "{}"\n'
                            'case "$*" in *"--audience public"*) exit 19;; esac\n')
            node.chmod(0o755)
            env = dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"],
                       SUPPORTED_SHA=sha, WORKER_SHA=sha)
            unconfigured = dict(env, SUPPORTED_SHA="", EVENT_SHA=sha)
            denied = subprocess.run(["bash", script], cwd=root, env=unconfigured, capture_output=True)
            self.assertEqual(denied.returncode, 2)
            self.assertFalse((root / "calls").exists())
            result = subprocess.run(["bash", script], cwd=root, env=env, capture_output=True)
            self.assertEqual(result.returncode, 19)
            self.assertEqual((root / "calls").read_text().splitlines(),
                             ["api:check", f"scripts/contract/check_compatibility.mts --audience public --base {sha} --review-report",
                              f"scripts/contract/check_compatibility.mts --audience worker --base {sha} --review-report"])

    def test_bundle_verifier_compares_payload(self):
        script = SCRIPTS / "tooling/repomix_snapshot.py"
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / "repo"
            subprocess.run(["git", "init", "-q", root], check=True)
            (root / "example.txt").write_bytes(b"hello <world>\r\n")
            manifest = Path(tmp) / "manifest.json"
            bundle = Path(tmp) / "bundle.xml"
            files = ElementTree.Element("files")
            file = ElementTree.SubElement(files, "file", path="example.txt")
            for payload, valid in [("wrong", False), ("hello <world>", True)]:
                with self.subTest(payload=payload):
                    subprocess.run([sys.executable, script, manifest], cwd=root, check=True)
                    file.text = payload
                    ElementTree.ElementTree(files).write(bundle)
                    result = subprocess.run([sys.executable, script, manifest, "--bundle", bundle],
                                            cwd=root, capture_output=True, text=True)
                    if valid:
                        self.assertEqual(result.returncode, 0, result.stderr)
                    else:
                        self.assertNotEqual(result.returncode, 0)
                        self.assertIn("Bundled content differs", result.stderr)


if __name__ == "__main__":
    unittest.main()
