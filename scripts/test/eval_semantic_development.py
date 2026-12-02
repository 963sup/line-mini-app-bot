"""Compare deterministic evidence retrieval on real repository tasks."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time
from xml.etree import ElementTree

ROOT = Path(__file__).resolve().parents[2]
CASES = {
    "issue_lifecycle": (
        ("backend/internal/business/issue",),
        r"func .*ApplyAuthorizedUpdate|issueentity\.ApplyAuthorizedUpdate|func TestManagedIssueLifecycle",
        {
            "backend/internal/business/issue/internal/domain/entity/issue.go",
            "backend/internal/business/issue/internal/application/command/issue.go",
            "backend/internal/business/issue/internal/domain/entity/issue_test.go",
        },
    ),
    "milestone_http_update": (
        (
            "api/contract/repository/milestones.yaml",
            "backend/internal/bootstrap/server.go",
            "backend/internal/business/milestone",
            "frontend/miniapp/src/business/repository/milestones",
        ),
        r'"operationId": "updateMilestone"|milestone(?:http|composition)\.Register|func .* UpdateMilestone\(|func CheckUpdate|func TestRepositoryMilestoneLifecycle|'
        r'client\.PATCH\("/api/v1/repositories/\{repositoryId\}/milestones/\{id\}"',
        {
            "api/contract/repository/milestones.yaml",
            "backend/internal/bootstrap/server.go",
            "backend/internal/business/milestone/composition/milestone.go",
            "backend/internal/business/milestone/internal/adapter/firestore/milestones.go",
            "backend/internal/business/milestone/internal/adapter/firestore/milestones_test.go",
            "backend/internal/business/milestone/internal/adapter/http/routes.go",
            "backend/internal/business/milestone/internal/domain/milestone.go",
            "frontend/miniapp/src/business/repository/milestones/RepositoryMilestonesView.tsx",
        },
    ),
    "summary_worker_lease": (
        ("backend/internal/business/summary",),
        r'j, claimed, err := s\.Store\.Claim|func TestSummaryLeaseTakeoverAndExpiryBlockPublication|'
        r'func \(s \*Summary\) Claim|Claim\(context\.Context, string, string\) \(summaryentity\.Job, bool, error\)$',
        {
            "backend/internal/business/summary/internal/application/summarization/summary.go",
            "backend/internal/business/summary/internal/application/port/summarization/summary.go",
            "backend/internal/business/summary/internal/adapter/firestore/documents_test.go",
            "backend/internal/business/summary/internal/adapter/firestore/ports.go",
        },
    ),
}


def run(*args, allowed=(0,), env=None):
    result = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, env=env, timeout=180)
    if result.returncode not in allowed:
        raise SystemExit(f"{args}: exit {result.returncode}\n{result.stderr}\n{result.stdout[-1000:]}")
    return result.stdout


def fingerprint():
    tracked = run("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
    digest = hashlib.sha256()
    for name in sorted(set(tracked.split("\0")) - {""}):
        path = ROOT / name
        if path.is_file() and not path.is_symlink():
            digest.update(name.encode() + b"\0" + hashlib.sha256(path.read_bytes()).digest())
    return digest.hexdigest()


def score(actual, expected, elapsed):
    return {
        "matched": len(actual & expected),
        "expected": len(expected),
        "false_negatives": sorted(expected - actual),
        "false_positives": sorted(actual - expected),
        "seconds": round(elapsed, 4),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--order", choices=("AB", "BA"), default="AB")
    args = parser.parse_args()
    before = fingerprint()
    head = run("git", "rev-parse", "HEAD").strip()
    cases = {case: {} for case in CASES}
    costs = {}
    temp_root = ROOT / ".cache" / "tmp"
    temp_root.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="semantic-eval-", dir=temp_root) as temporary:
        for variant in args.order:
            start = time.perf_counter()
            bundle = {}
            graph_paths = set()
            if variant == "A":
                output = run("bash", "scripts/tooling/rebuild_go_index.sh", "all",
                             env={**os.environ, "GO_INDEX_OUTPUT_PARENT": temporary})
                index = Path(next(line.removeprefix("Go analysis directory: ") for line in
                                  output.splitlines() if line.startswith("Go analysis directory: ")))
                files = ElementTree.parse(index / "go.xml").findall(".//files/file")
                bundle = {file.attrib["path"]: file.text or "" for file in files}
                graph = index / "source/graphify-out/graph.json"
                graph_paths = {node.get("source_file") for node in json.loads(graph.read_text())["nodes"]}
                costs[variant] = {
                    "index_commands": 1,
                    "index_bytes": sum(path.stat().st_size for path in
                                       (graph, index / "go.xml", index / "packages.jsonstream")),
                    "repomix_estimated_tokens": int(re.search(r"Total Tokens:\s+([\d,]+)", output)[1]
                                                    .replace(",", "")),
                }
            else:
                costs[variant] = {"index_commands": 0, "index_bytes": 0, "repomix_estimated_tokens": 0}
            costs[variant]["setup_seconds"] = round(time.perf_counter() - start, 4)
            for case, (scope, pattern, gold) in CASES.items():
                start = time.perf_counter()
                options = ("--no-config", "--files-with-matches")
                if variant == "A":
                    actual = set(run("rg", *options, "--glob", "!*.go", pattern, *scope,
                                     allowed=(0, 1)).splitlines())
                    actual.update(path for path in graph_paths & bundle.keys()
                                  if any(path == base or path.startswith(base + "/") for base in scope)
                                  and re.search(pattern, bundle[path], re.MULTILINE))
                else:
                    actual = set(run("rg", *options, pattern, *scope, allowed=(0, 1)).splitlines())
                cases[case][variant] = score(actual, gold, time.perf_counter() - start)

    if fingerprint() != before or run("git", "rev-parse", "HEAD").strip() != head:
        raise SystemExit("Repository inputs changed during the comparison")
    print(json.dumps({"head": head, "worktree_sha256": before, "order": args.order,
                      "cost": costs, "cases": cases}, indent=2))
    return any(result["B"]["false_negatives"] or result["B"]["false_positives"] for result in cases.values())


if __name__ == "__main__":
    raise SystemExit(main())
