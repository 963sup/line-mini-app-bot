"""Regression cases for selecting an immutable production candidate."""
import io
import json
import sys
import tempfile
from urllib.error import HTTPError
from urllib.parse import parse_qs, urlsplit
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "release"))
from release_lock import change_lock
from check_release import REPO, WORKFLOW, verify_main_build_ci
from verify_candidate import smoke_test_tagged_candidate


class ReleaseGate(unittest.TestCase):
    sha = "a" * 40

    def verify_build(self, *, revision=None, main=None, runs=None):
        source = {"revision": revision or self.sha, "url": f"https://github.com/{REPO}.git"}
        build = {"buildTriggerId": "trigger", "sourceProvenance": {"resolvedGitSource": source}}

        def read(path):
            if path.startswith("git/ref/"):
                return {"object": {"sha": main or self.sha}}
            return {"workflow_runs": runs}

        return verify_main_build_ci(self.sha, build, read)

    def test_lock_generation_guards_competing_owners(self):
        name = "releases/project/region/service.lock"
        current = None
        serial = 0

        def storage(request, timeout):
            nonlocal current, serial
            url = urlsplit(request.full_url)
            query = parse_qs(url.query)
            if request.get_method() == "POST":
                self.assertEqual(url.path, "/upload/storage/v1/b/bucket/o")
                self.assertEqual(query, {"uploadType": ["media"], "name": [name], "ifGenerationMatch": ["0"]})
                if current is None:
                    serial += 1
                    current = str(serial)
                    return io.BytesIO(json.dumps({"name": name, "generation": current}).encode())
            else:
                self.assertEqual(request.get_method(), "DELETE")
                self.assertEqual(url.path, "/storage/v1/b/bucket/o/releases%2Fproject%2Fregion%2Fservice.lock")
                if query["ifGenerationMatch"] == [current]:
                    current = None
                    return io.BytesIO()
            raise HTTPError(request.full_url, 412, "Precondition Failed", {}, None)

        temp_root = Path(__file__).resolve().parents[2] / ".cache" / "tmp"
        temp_root.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=temp_root) as first, tempfile.TemporaryDirectory(dir=temp_root) as second:
            a, b = Path(first), Path(second)
            for directory in (a, b):
                (directory / "release-owner").write_text(directory.name)
            change_lock("acquire", "bucket", name, a, "test", storage)
            with self.assertRaises(HTTPError):
                change_lock("acquire", "bucket", name, b, "test", storage)
            self.assertFalse((b / "lock-generation").exists())
            change_lock("release", "bucket", name, a, "test", storage)
            change_lock("acquire", "bucket", name, b, "test", storage)
            with self.assertRaises(HTTPError):
                change_lock("release", "bucket", name, a, "test", storage)
            self.assertEqual(current, "2")

    def test_candidate_selection(self):
        run = dict(head_sha=self.sha, head_branch="main", event="push", path=WORKFLOW,
                   status="completed", conclusion="success", html_url="evidence")
        self.assertEqual(self.verify_build(runs=[run]), "evidence")
        for changes in [dict(head_sha="b"*40), dict(event="pull_request"), dict(conclusion="failure"),
                        dict(status="in_progress"), dict(path=".github/workflows/other.yml")]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                self.verify_build(runs=[dict(run, **changes), run])
        for kwargs in [dict(main="b"*40), dict(revision="b"*40), dict(runs=[])]:
            with self.subTest(kwargs=kwargs), self.assertRaises(ValueError):
                self.verify_build(**kwargs)

    def test_promotion_failure_restores_traffic(self):
        from promote import publish
        events = []

        def verify(forward):
            events.append(("verify", forward))
            if forward:
                raise ValueError("new service unhealthy")

        with self.assertRaisesRegex(ValueError, "unhealthy"):
            publish(lambda forward: events.append(("traffic", forward)), verify)
        self.assertEqual(events, [("traffic", True), ("verify", True),
                                  ("traffic", False), ("verify", False)])

    def test_successful_promotion_keeps_candidate_live(self):
        from promote import publish
        events = []
        publish(events.append, events.append)
        self.assertEqual(events, [True, True])

    def test_smoke_refuses_active_candidate(self):
        traffic = [{"tag":"candidate", "revisionName":"new"}, {"revisionName":"new", "percent":100}]
        with self.assertRaisesRegex(ValueError, "production traffic"):
            smoke_test_tagged_candidate({"status":{"traffic":traffic}}, "candidate")


if __name__ == "__main__":
    unittest.main()
