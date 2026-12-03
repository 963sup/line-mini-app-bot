"""Select software verification from locally recorded, stable acceptance evidence."""
import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path
import platform
import shlex
import shutil
import subprocess
import sys
import time

from affected import ROOT, select

sys.path.insert(0, str(ROOT / "scripts/tooling"))
from worktree_snapshot import capture, digest

FULL = ["bash", "scripts/check/verify.sh"]
RECORDER = "scripts/tooling/record_check.sh"
SUCCESS = "command=0\nlog=0\nsnapshot=0\nsources=unchanged\n"


def fingerprint(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True).encode()).hexdigest()


def runtime():
    versions = {}
    for command in (["scripts/tooling/go.sh", "version"], ["node", "--version"],
                    ["pnpm", "--version"], ["python3", "--version"]):
        versions[command[0]] = subprocess.check_output(command, text=True).strip()
    for tool in ("chromium", "playwright", "st"):
        executable = shutil.which(tool)
        versions[tool] = subprocess.check_output([executable, "--version"], text=True).strip() if executable else None
    environment = {k: v for k, v in os.environ.items() if k.startswith(
        ("GO", "CGO", "NODE", "PNPM", "PLAYWRIGHT", "MINIAPP", "LINE_", "CHECK_", "PYTHON", "FIRESTORE", "CANDIDATE", "CI", "GITHUB_ACTIONS"))
        and not k.startswith(("CHECK_RETRY_", "CHECK_EVIDENCE_"))}
    return fingerprint([platform.platform(), versions, environment, os.environ.get("PATH")])


def newest(attempts, *fields):
    for attempt in attempts:
        try:
            lines = (attempt / "command").read_text().splitlines()
        except (OSError, UnicodeError):
            continue
        if all(field in lines for field in fields):
            return attempt
    return None


def evidence(attempt, *, hosted_sha=None):
    try:
        if (attempt / "result").read_text() != SUCCESS:
            return
        if hosted_sha is None:
            expected = "".join(f"{digest(attempt / name)}  {name}\n" for name in (
                "command", "worktree", "output.log", "sources-before.json", "sources-after.json"))
            if expected != (attempt / "checksums").read_text():
                return
        before = (attempt / "sources-before.json").read_bytes()
        if before != (attempt / "sources-after.json").read_bytes():
            return
        manifest = json.loads(before)
        if hosted_sha is not None and manifest["head"] != hosted_sha:
            return
        return manifest["entries"]
    except (OSError, KeyError, ValueError):
        return


def verify(options):
    start = time.monotonic()
    state = capture(ROOT)
    signature = runtime()
    checks = ROOT / ".artifacts/checks"
    attempts = sorted(checks.glob("*"), key=lambda path: path.stat().st_mtime_ns, reverse=True)
    entries = state["entries"]
    full = None
    baseline = None
    runtime_field = "VERIFY_RUNTIME=" + signature
    if not options.full:
        full = newest(attempts, "command=bash scripts/check/verify.sh ", runtime_field)
        baseline = evidence(full) if full else None
        # CI downloads the original artifacts only from the successful main
        # push for the PR base SHA. Local attempts always require checksums.
        hosted = os.environ.get("VERIFY_BASE_EVIDENCE")
        sha = os.environ.get("VERIFY_BASE_SHA")
        if not full and hosted and sha and os.environ.get("GITHUB_ACTIONS") == "true":
            full = newest(sorted(Path(hosted).iterdir()), "command=bash scripts/check/verify.sh ",
                          "head=" + sha, runtime_field)
            baseline = evidence(full, hosted_sha=sha) if full else None
        if baseline is None:
            full = None
    paths = sorted(k for k in baseline.keys() | entries.keys()
                   if baseline.get(k) != entries.get(k)) if full else []
    commands = [FULL]
    environment = os.environ.copy()
    if full:
        try:
            commands, environment = select(path for path in paths if path != "scripts/tooling/context_catalog.py")
        except (OSError, subprocess.CalledProcessError, ValueError) as exc:
            print("Dependency resolution failed:", exc, flush=True)
            commands = [FULL]
    if commands == [["pnpm", "verify:full"]]:
        commands = [FULL]
    plan = fingerprint([full.name if full else None, entries, commands])
    reused = full if full and not commands else None
    if commands and commands != [FULL]:
        attempt = newest(attempts, "VERIFY_PLAN=" + plan, runtime_field)
        if attempt and evidence(attempt) == entries:
            reused = attempt
    mode = "reuse" if reused else "full" if commands == [FULL] else "affected"
    print(json.dumps(dict(head=state["head"], mode=mode, baseline=str(full) if full else None,
                          changed=paths, commands=commands, reused=str(reused) if reused else None)),
          flush=True)
    if not reused and not options.dry_run:
        command = FULL if commands == [FULL] else ["bash", "-ec", " && ".join(map(shlex.join, commands))]
        env = {**environment, "VERIFY_RUNTIME": signature, "VERIFY_PLAN": plan}
        subprocess.run([RECORDER, *command], env=env, check=True)
    if capture(ROOT) != state:
        raise SystemExit("Inputs changed while verifying; repeat against the current worktree")
    print(f"{mode}: {time.monotonic() - start:.2f}s", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--full", action="store_true", help="always execute final full verification")
    parser.add_argument("--dry-run", action="store_true")
    options = parser.parse_args()
    os.chdir(ROOT)
    lock = ROOT / ".artifacts/adaptive.lock"
    lock.parent.mkdir(exist_ok=True)
    with lock.open("a") as stream:
        fcntl.flock(stream, fcntl.LOCK_EX)
        verify(options)
