"""Validate the immutable execution role, deployed configuration and traffic."""
import json
import re
import sys
from copy import deepcopy
from pathlib import Path


def env(revision):
    container, = revision["spec"]["containers"]
    return {entry["name"]: entry.get("value", "") for entry in container["env"]}


def check_revision(revision, name, image, sha, role):
    container, = revision["spec"]["containers"]
    if len(env(revision)) != len(container["env"]):
        raise ValueError("Duplicate environment variable")
    for entry in container["env"]:
        if "valueFrom" in entry:
            ref = entry["valueFrom"].get("secretKeyRef", {})
            if not ref.get("name") or not re.fullmatch(r"[1-9][0-9]*", ref.get("key", "")):
                raise ValueError(f"Unpinned secret reference for {entry['name']}")
    if (revision["metadata"]["name"] != name or revision["status"]["imageDigest"] != image
            or revision["metadata"]["labels"].get("commit-sha") != sha
            or not any(c["type"] == "Ready" and c["status"] == "True" for c in revision["status"]["conditions"])
            or env(revision).get("RUNTIME_EXECUTION_ROLE") != role
            or container.get("command") != ["/server"] or container.get("args")):
        raise ValueError(f"Unexpected revision identity, readiness or execution role: {name}")


def execution_config(revision, scheduler_account=None):
    spec = deepcopy(revision["spec"])
    container, = spec["containers"]
    if scheduler_account is not None:
        bindings = [e for e in container["env"] if e["name"] == "DELIVERY_SCHEDULER_ACCOUNT"]
        if (len(bindings) != 1 or "valueFrom" in bindings[0]
                or bindings[0].get("value", "") not in ("", scheduler_account)):
            raise ValueError("Unexpected scheduler identity binding")
        bindings[0]["value"] = scheduler_account
    container["env"] = sorted((e for e in container["env"] if e["name"] != "RUNTIME_EXECUTION_ROLE"),
                              key=lambda e: e["name"])
    annotations = revision["metadata"].get("annotations", {})
    runtime = {k: v for k, v in annotations.items() if k.startswith(("autoscaling.", "run.googleapis.com/"))
               and k not in {"run.googleapis.com/operation-id", "run.googleapis.com/client-name",
                             "run.googleapis.com/client-version"}}
    return spec, runtime


def check_traffic(before, after, candidate, tag, serving=None):
    old, = [t["revisionName"] for t in before if t.get("percent") == 100]
    actual = [(t["revisionName"], t["percent"]) for t in after if t.get("percent")]
    if actual != [(serving or old, 100)] or any(t.get("percent") for t in after if t["revisionName"] == candidate):
        raise ValueError("Unexpected default traffic")
    tags = {t["tag"]: t["revisionName"] for t in before if t.get("tag")}
    if not serving:
        tags[tag] = candidate
    if {t["tag"]: t["revisionName"] for t in after if t.get("tag")} != tags:
        raise ValueError("Unexpected revision tags")


def check(workspace, promoted):
    read = lambda name: json.loads((workspace / name).read_text())
    candidate = (workspace / "candidate-revision").read_text().strip()
    image = (workspace / "release-image").read_text().strip()
    _, sha = (workspace / "release-owner").read_text().split()
    check_revision(read("candidate.json"), candidate, image, sha, "candidate")
    serving = (workspace / "serving-revision").read_text().strip() if promoted else None
    check_traffic(read("prior-service.json")["status"]["traffic"], read("service.json")["status"]["traffic"],
                  candidate, (workspace / "candidate-tag").read_text().strip(), serving)


if __name__ == "__main__":
    check(Path(sys.argv[1]), sys.argv[2:] == ["--final", "true"])
