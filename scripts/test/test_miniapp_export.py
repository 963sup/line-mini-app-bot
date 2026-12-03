"""Exercise the build and browser snapshot entry points with a paused Next.js process."""

from pathlib import Path
import os
import shutil
import subprocess
import tempfile
import time
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "frontend/miniapp/scripts/static_export.sh"


class MiniAppExportTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.script = self.root / "miniapp/scripts/static_export.sh"
        self.script.parent.mkdir(parents=True)
        shutil.copyfile(SCRIPT, self.script)
        binary = self.root / "bin"
        binary.mkdir()
        for name, content in {
            "pnpm": 'test "$1" = prepare-assets',
            "next": """
set -eu
test "$1" = build
mkdir -p out/_next/static
echo "$GENERATION" > out/index.html
if [ -n "${READY:-}" ]; then
  touch "$READY"
  read -r ignored < "$RELEASE"
fi
if [ -n "${FAIL_BUILD:-}" ]; then exit 7; fi
echo "$GENERATION" > out/_next/static/chunk.js
""",
        }.items():
            executable = binary / name
            executable.write_text("#!/bin/sh\n" + content + "\n")
            executable.chmod(0o755)
        self.env = {**os.environ, "PATH": f"{binary}:{os.environ['PATH']}", "GENERATION": "A"}
        self.env.pop("MINIAPP_BUILD_SNAPSHOT", None)

    def cmd(self, *args, **changes):
        return subprocess.run(["bash", self.script, *args], env=self.env | changes,
                              capture_output=True, text=True, timeout=10)

    def assert_export(self, directory, generation):
        for path in ["index.html", "_next/static/chunk.js"]:
            self.assertEqual((directory / path).read_text().strip(), generation)

    def test_snapshot_waits_for_build_and_pins_generation(self):
        first = self.root / "first"
        self.assertEqual(self.cmd("build", MINIAPP_BUILD_SNAPSHOT=str(first)).returncode, 0)
        ready, release = self.root / "ready", self.root / "release"
        os.mkfifo(release)
        build_env = self.env | {"GENERATION": "B", "READY": str(ready), "RELEASE": str(release)}
        second = self.root / "second"
        with subprocess.Popen(["bash", self.script, "build"], env=build_env) as build:
            try:
                deadline = time.monotonic() + 5
                while not ready.exists():
                    if build.poll() is not None or time.monotonic() > deadline:
                        self.fail("build did not reach partial export")
                    time.sleep(0.01)
                with subprocess.Popen(["bash", self.script, "snapshot", second], env=self.env) as snapshot:
                    try:
                        with self.assertRaises(subprocess.TimeoutExpired):
                            snapshot.wait(timeout=0.2)
                    finally:
                        with release.open("w") as writer:
                            writer.write("continue\n")
                    self.assertEqual(snapshot.wait(timeout=5), 0)
            finally:
                if not ready.exists():
                    build.kill()
            self.assertEqual(build.wait(timeout=5), 0)
        self.assert_export(first, "A")
        self.assert_export(second, "B")

    def test_failed_build_cannot_supply_partial_output(self):
        self.assertEqual(self.cmd("build").returncode, 0)
        destination = self.root / "failed"
        self.assertEqual(self.cmd("build", GENERATION="B", FAIL_BUILD="1",
                                  MINIAPP_BUILD_SNAPSHOT=str(destination)).returncode, 7)
        self.assertNotEqual(self.cmd("snapshot", destination).returncode, 0)
        self.assertFalse(destination.exists())
        self.assertEqual(self.cmd("build", GENERATION="C", MINIAPP_BUILD_SNAPSHOT=str(destination)).returncode, 0)
        self.assert_export(destination, "C")


if __name__ == "__main__":
    unittest.main()
