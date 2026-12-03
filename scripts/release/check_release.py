"""Verify source provenance and the latest push CI for the current main commit."""
import json
import re
import sys
import time
from pathlib import Path
from urllib.request import Request, urlopen

REPO = "963sup/line-mini-app-bot"
WORKFLOW = ".github/workflows/check.yml"


def github(path):
    request = Request(f"https://api.github.com/repos/{REPO}/{path}",
                      headers={"Accept": "application/vnd.github+json", "User-Agent": "release-verifier"})
    with urlopen(request, timeout=15) as response:
        return json.load(response)


class PendingCI(ValueError):
    pass


def verify_main_build_ci(sha, build, read=github):
    source = build.get("sourceProvenance", {}).get("resolvedGitSource", {})
    if (not re.fullmatch(r"[0-9a-f]{40}", sha) or not build.get("buildTriggerId")
            or source.get("revision") != sha or source.get("url", "").removesuffix(".git") != f"https://github.com/{REPO}"):
        raise ValueError("Expected a trigger build with resolved GitHub source at the requested SHA")
    if read("git/ref/heads/main")["object"]["sha"] != sha:
        raise ValueError("Candidate has been superseded on main")
    runs = read(f"actions/workflows/check.yml/runs?branch=main&event=push&head_sha={sha}&per_page=1")["workflow_runs"]
    if not runs:
        raise PendingCI("No push CI for this SHA")
    run = runs[0]
    if run["head_sha"] == sha and run["status"] != "completed":
        raise PendingCI("Push CI still running")
    if (run["head_sha"], run["head_branch"], run["event"], run["path"], run["status"], run["conclusion"]) != (
            sha, "main", "push", WORKFLOW, "completed", "success"):
        raise ValueError("Latest check.yml push run for candidate must be complete and successful")
    return run["html_url"]


if __name__ == "__main__":
    sha, filename = sys.argv[1:3]
    build = json.loads(Path(filename).read_text())
    deadline = time.monotonic() + (1800 if "--wait" in sys.argv[3:] else 0)
    while True:
        try:
            print(verify_main_build_ci(sha, build))
            break
        except PendingCI:
            if time.monotonic() >= deadline:
                raise
            time.sleep(75)
