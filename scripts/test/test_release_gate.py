"""Regression cases for selecting an immutable production candidate."""
from test_promotion import PromotionTests, EvidenceTests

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

    def test_lock_transfer_requires_exact_owner_and_generation(self):
        name = "releases/project/region/service.lock"
        body = b"prepared"
        generation = "41"
        writes = []

        def storage(req, timeout):
            nonlocal generation, body
            query = parse_qs(urlsplit(req.full_url).query)
            if req.get_method() == "POST":
                if query["ifGenerationMatch"] != [generation]:
                    raise HTTPError(req.full_url, 412, "stale", {}, None)
                writes.append(req.data)
                generation = "42"
                body = req.data
                return io.BytesIO(json.dumps(dict(name=name, generation=generation)).encode())
            if "alt" in query:
                self.assertEqual(query["generation"], [generation])
                return io.BytesIO(body)
            return io.BytesIO(json.dumps(dict(name=name, generation=generation)).encode())

        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            (directory / "release-owner").write_bytes(b"activation")
            with self.assertRaisesRegex(ValueError, "owns"):
                change_lock("transfer", "bucket", name, directory, "token", storage, prior_owner=b"wrong")
            self.assertFalse(writes)
            change_lock("transfer", "bucket", name, directory, "token", storage, prior_owner=b"prepared")
            self.assertEqual((directory / "lock-generation").read_text(), "42")
            with self.assertRaisesRegex(ValueError, "owns"):
                change_lock("transfer", "bucket", name, directory, "token", storage, prior_owner=b"prepared")
            self.assertEqual(writes, [b"activation"])

    def test_transfer_race_does_not_replace_competing_generation(self):
        name = "releases/project/region/service.lock"
        def storage(request, timeout):
            query = parse_qs(urlsplit(request.full_url).query)
            if request.get_method() == "POST":
                self.assertEqual(query["ifGenerationMatch"], ["41"])
                raise HTTPError(request.full_url, 412, "another activation won", {}, None)
            if "alt" in query:
                return io.BytesIO(b"prep")
            return io.BytesIO(json.dumps({"name": name, "generation": "41"}).encode())
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp)
            (directory / "release-owner").write_bytes(b"activation")
            with self.assertRaises(HTTPError) as caught:
                change_lock("transfer", "bucket", name, directory, "token", storage, prior_owner=b"prep")
            self.assertEqual(caught.exception.code, 412)
            self.assertFalse((directory / "lock-generation").exists())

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

    def test_smoke_refuses_active_candidate(self):
        traffic = [{"tag":"candidate", "revisionName":"new"}, {"revisionName":"new", "percent":100}]
        with self.assertRaisesRegex(ValueError, "production traffic"):
            smoke_test_tagged_candidate({"status":{"traffic":traffic}}, "candidate")


if __name__ == "__main__":
    unittest.main()
