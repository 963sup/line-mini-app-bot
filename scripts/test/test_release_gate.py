"""Regression cases for selecting an immutable production candidate."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "release"))
from check_release import REPO, WORKFLOW, verify
from verify_candidate import verify as smoke


class ReleaseGate(unittest.TestCase):
    sha = "a" * 40

    def verify(self, *, revision=None, main=None, runs=None):
        source = {"revision": revision or self.sha, "url": f"https://github.com/{REPO}.git"}
        build = {"buildTriggerId": "trigger", "sourceProvenance": {"resolvedGitSource": source}}
        return verify(self.sha, build, lambda path: {"object": {"sha": main or self.sha}}
                      if path.startswith("git/ref/") else {"workflow_runs": runs})

    def test_candidate_selection(self):
        run = dict(head_sha=self.sha, head_branch="main", event="push", path=WORKFLOW,
                   status="completed", conclusion="success", html_url="evidence")
        self.assertEqual(self.verify(runs=[run]), "evidence")
        for changes in [dict(head_sha="b"*40), dict(event="pull_request"), dict(conclusion="failure"),
                        dict(status="in_progress"), dict(path=".github/workflows/other.yml")]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                self.verify(runs=[dict(run, **changes), run])
        for kwargs in [dict(main="b"*40), dict(revision="b"*40), dict(runs=[])]:
            with self.subTest(kwargs=kwargs), self.assertRaises(ValueError):
                self.verify(**kwargs)

    def test_smoke_refuses_active_candidate(self):
        traffic = [{"tag":"candidate", "revisionName":"new"}, {"revisionName":"new", "percent":100}]
        with self.assertRaisesRegex(ValueError, "production traffic"):
            smoke({"status":{"traffic":traffic}}, "candidate")


if __name__ == "__main__":
    unittest.main()
