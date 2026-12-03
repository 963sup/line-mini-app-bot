"""Regression tests for development check selection."""
import contextlib
import io
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "check"))
import affected


class SelectionTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.rows = ""
        for pkg, imports, tests in [
            ("base", "", ""), ("service", "base", ""), ("app", "service", ""),
            ("client", "", "service"), ("other", "", ""),
        ]:
            directory = self.root / "backend" / pkg
            directory.mkdir(parents=True)
            for name in ("code.go", "code_test.go"):
                (directory / name).touch()
            self.rows += f"{directory}\t{pkg}\t{imports}\t{tests}\n"

    def plan(self, *paths):
        args = ["affected", "--dry-run"]
        for path in paths:
            args.extend(["--path", path])
        with patch.object(affected, "ROOT", self.root), patch.object(sys, "argv", args), \
             patch.object(affected, "output", side_effect=lambda *a: b"HEAD" if a[0] == "git"
                          else self.rows.encode()), contextlib.redirect_stdout(io.StringIO()) as log:
            affected.main()
        return log.getvalue().splitlines()

    def test_test_only(self):
        self.assertEqual(self.plan("backend/base/code_test.go"),
                         ["+ bash scripts/test/firestore_emulator.sh base"])

    def test_dispatch_rename_and_importers(self):
        self.assertEqual(self.plan("backend/base/old.gen.go", "backend/base/code.go",
                                   "scripts/generate/static_dispatch.mts"),
                         ["+ pnpm api:check",
                          "+ bash scripts/test/firestore_emulator.sh app base client service"])

    def test_fallback(self):
        for path in ("backend/base/deleted.go", "backend/deleted/code.gen.go", "package.json"):
            with self.subTest(path=path):
                self.assertEqual(self.plan(path), ["+ pnpm verify:full"])


if __name__ == "__main__":
    unittest.main()
