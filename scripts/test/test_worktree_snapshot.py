"""Exercise source identities against isolated Git working trees."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "tooling/worktree_snapshot.py"


class WorktreeSnapshot(unittest.TestCase):
    def test_identity_includes_head_execution_and_symbolic_links_from_any_subdirectory(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            repo = base / "repo"
            subprocess.run(["git", "init", "-q", repo], check=True)
            sub = repo / "sub"
            sub.mkdir()
            target = repo / "file"
            target.write_text("bytes")
            target.chmod(0o644)
            link = sub / "link"
            link.symlink_to("../file")

            def snapshot():
                output = base / "snapshot.json"
                subprocess.run([sys.executable, SCRIPT, output], cwd=sub, check=True)
                return json.loads(output.read_text())

            initial = snapshot()
            self.assertIsNone(initial["head"])
            self.assertEqual(set(initial["entries"]), {"file", "sub/link"})
            target.chmod(0o755)
            changed = snapshot()
            self.assertNotEqual(changed, initial)
            self.assertEqual(changed["entries"]["file"]["sha256"], initial["entries"]["file"]["sha256"])
            link.unlink()
            link.symlink_to("dangling")
            dangling = snapshot()
            self.assertNotEqual(dangling, changed)
            self.assertEqual(dangling["entries"]["sub/link"], {"kind": "symlink", "target": "dangling"})
            subprocess.run(["git", "-c", "user.name=Test", "-c", "user.email=test@example.org",
                            "commit", "--allow-empty", "-qm", "same tree"], cwd=repo, check=True)
            committed = snapshot()
            self.assertEqual(committed["entries"], dangling["entries"])
            self.assertNotEqual(committed["head"], dangling["head"])

    def test_paths_under_replaced_directory_do_not_follow_external_symlinks(self):
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            repo = base / "repo"
            subprocess.run(["git", "init", "-q", repo], check=True)
            old = repo / "pkg"
            old.mkdir()
            (old / "main").write_text("internal")
            subprocess.run(["git", "add", "pkg"], cwd=repo, check=True)
            external = base / "elsewhere"
            old.rename(external)
            old.symlink_to(external, target_is_directory=True)
            output = base / "snapshot.json"
            subprocess.run([sys.executable, SCRIPT, output], cwd=repo, check=True)
            entries = json.loads(output.read_text())["entries"]
            self.assertEqual(set(entries), {"pkg"})
            self.assertEqual(entries["pkg"]["kind"], "symlink")

if __name__ == "__main__":
    unittest.main()
