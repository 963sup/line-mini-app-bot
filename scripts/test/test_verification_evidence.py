"""Regression tests for checks that accept repository verification evidence."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from xml.etree import ElementTree

SCRIPTS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SCRIPTS / "check"))
from check_go_test_results import verify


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
