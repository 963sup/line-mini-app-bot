"""Replay CLI telemetry through the trial runner without a model or external services."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

RUNNER = Path(__file__).with_name("run.py")
ANSWER = {"type": "item.completed", "item": {"type": "agent_message", "text": "Evidence"}}
END = {"type": "turn.completed", "usage": {"input_tokens": 10, "cached_input_tokens": 3, "output_tokens": 2}}


class TrialEvidence(unittest.TestCase):
    def replay(self, events, *, exit_code=0, leak=False):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            repo = root / "repo"
            repo.mkdir()
            if leak:
                key = repo / "scripts/test/agent_skills_eval.md"
                key.parent.mkdir(parents=True)
                key.touch()
            cli = root / "codex"
            cli.write_text("#!/bin/sh\ncat \"$EVENT_FIXTURE\"\nexit \"$FIXTURE_STATUS\"\n")
            cli.chmod(0o700)
            fixture = root / "fixture"
            fixture.write_text("\n".join(json.dumps(e) if not isinstance(e, str) else e for e in events))
            out = root / "out"
            proc = subprocess.run([sys.executable, RUNNER, "--repo", repo, "--output", out,
                                   "--case", "N", "--arm", "none", "--model", "fixture", "--effort", "low"],
                                  env={**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"],
                                       "EVENT_FIXTURE": str(fixture), "FIXTURE_STATUS": str(exit_code)},
                                  capture_output=True, text=True)
            return proc.returncode, out.exists()

    def test_recorded_trials(self):
        cases = [
            ("complete", [ANSWER, END], 0, True),
            ("no completion", [ANSWER], 0, False),
            ("nonzero CLI exit", [ANSWER, END], 1, False),
            ("corrupt event", ["broken", ANSWER, END], 0, False),
            ("missing model output", [END], 0, False),
            ("invalid usage", [ANSWER, dict(END, usage={"output_tokens": -1})], 0, False),
        ]
        for name, events, status, expected in cases:
            with self.subTest(name=name):
                code, recorded = self.replay(events, exit_code=status)
                self.assertTrue(recorded)
                self.assertEqual(code == 0, expected)

    def test_worker_with_answer_key_is_rejected_before_launch(self):
        code, recorded = self.replay([ANSWER, END], leak=True)
        self.assertNotEqual(code, 0)
        self.assertFalse(recorded)


if __name__ == "__main__":
    unittest.main()
