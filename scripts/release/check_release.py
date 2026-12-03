"""Verify source provenance and the latest push CI for the current main commit."""
import json
import re
import os
import subprocess
import sys
import time
import tempfile
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

REPO = "963sup/line-mini-app-bot"
WORKFLOW = ".github/workflows/check.yml"


def github(path):
    request = Request(f"https://api.github.com/repos/{REPO}/{path}",
                      headers={"Accept": "application/vnd.github+json", "User-Agent": "release-verifier"})
    with urlopen(request, timeout=15) as response:
        return json.load(response)


def sync_contract_window(root):
    """Copy the repository variable for offline replay. CI reads the variable directly."""
    cache = root / ".cache/contract-support-window.json"
    cache.parent.mkdir(exist_ok=True)
    record = {"head": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True).strip()}
    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN")
    url = f"https://api.github.com/repos/{REPO}/actions/variables/CONTRACT_SUPPORT_WINDOW"
    request = Request(url, headers={"Accept": "application/vnd.github+json"})
    if token:
        request.add_unredirected_header("Authorization", "Bearer " + token)
    try:
        with urlopen(request, timeout=15) as response:
            if response.url != url:
                raise ValueError("Unexpected repository variable redirect")
            variable = json.load(response)
        if variable["name"] != "CONTRACT_SUPPORT_WINDOW" or not isinstance(variable["value"], str):
            raise ValueError("Unexpected repository variable")
        record.update(value=variable["value"], updatedAt=variable["updated_at"])
    except HTTPError as error:
        record["error"] = f"GitHub repository variable returned HTTP {error.code}"
    except (OSError, ValueError, KeyError) as error:
        record["error"] = f"Could not read the support declaration ({type(error).__name__})"
    with tempfile.NamedTemporaryFile(mode="w", dir=cache.parent, delete=False) as temp:
        json.dump(record, temp)
    os.replace(temp.name, cache)
    print(record.get("error", "Retrieved the release support declaration"), file=sys.stderr)


def contract_window(raw, root):
    """Resolve an approved support declaration against the immutable Git objects in this checkout."""
    def git(*args):
        return subprocess.check_output(["git", *args], cwd=root, text=True).strip()

    if git("rev-parse", "--is-shallow-repository") != "false":
        raise ValueError("Fetch the full release history and annotated tags")
    tags = git("for-each-ref", "--merged=HEAD", "--sort=-version:refname",
               "--format=%(objecttype) %(refname:strip=2)", "refs/tags")
    latest = next((line[4:] for line in tags.splitlines() if
                   re.fullmatch(r"tag v[0-9]+\.[0-9]+\.[0-9]+", line)), None)
    if not latest:
        raise ValueError("No reachable annotated product release; release evidence required")
    published = git("rev-parse", "--verify", f"refs/tags/{latest}^{{commit}}")
    result = {"candidate": git("rev-parse", "HEAD"), "tag": latest, "published": published,
              "decision": None, "public": [published], "worker": [], "error": None}
    try:
        if not raw and os.environ.get("GITHUB_ACTIONS") != "true":
            cache = root / ".cache/contract-support-window.json"
            if cache.is_file():
                snapshot = json.loads(cache.read_text())
                if snapshot["head"] != result["candidate"]:
                    raise ValueError("Support snapshot belongs to a different checkout")
                if "error" in snapshot:
                    raise ValueError(snapshot["error"])
                raw = snapshot["value"]
                result["updatedAt"] = snapshot["updatedAt"]
        if not raw:
            raise ValueError("Missing approved CONTRACT_SUPPORT_WINDOW")
        policy = json.loads(raw)
        if not isinstance(policy, dict) or set(policy) != {"release", "decision", "public", "worker"}:
            raise ValueError("Expected release, decision, public and worker in the support declaration")
        if policy["release"] != {"tag": latest, "commit": published}:
            raise ValueError("Declared release differs from the reachable annotated release tag and peeled commit")
        if not isinstance(policy["decision"], str) or not re.fullmatch(
                rf"https://github\.com/{REPO}/issues/[1-9][0-9]*#issuecomment-[1-9][0-9]*", policy["decision"]):
            raise ValueError("Expected the release owner's support decision permalink")
        result["decision"] = policy["decision"]
        errors = []
        for audience in ("public", "worker"):
            commits = policy[audience]
            if not isinstance(commits, list) or not commits:
                errors.append(f"Expected a nonempty {audience} support window")
                continue
            for commit in commits:
                if (not isinstance(commit, str) or not re.fullmatch("[0-9a-f]{40}", commit)
                        or subprocess.run(["git", "cat-file", "-t", commit], cwd=root, text=True,
                                          capture_output=True).stdout.strip() != "commit"
                        or subprocess.run(["git", "merge-base", "--is-ancestor", commit, "HEAD"], cwd=root).returncode):
                    errors.append(f"Invalid {audience} baseline; expected an ancestor commit object")
                    continue
                if commit not in result[audience]:
                    result[audience].append(commit)
            if audience == "public" and published not in commits:
                errors.append("The public support window must include the declared release")
        if errors:
            raise ValueError("; ".join(errors))
    except (ValueError, TypeError, KeyError, OSError) as error:
        result["error"] = str(error)
    return result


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
    if sys.argv[1:] == ["--sync-contract-window"]:
        sync_contract_window(Path(__file__).resolve().parents[2])
        sys.exit(0)
    if sys.argv[1:] == ["--contract-window"]:
        try:
            print(json.dumps(contract_window(os.environ.get("CONTRACT_SUPPORT_WINDOW"),
                                             Path.cwd()), indent=2))
        except (ValueError, subprocess.CalledProcessError) as error:
            sys.exit(str(error))
        sys.exit(0)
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
