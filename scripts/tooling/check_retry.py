"""Identify matching acceptance attempts and record their retry lineage."""
import hashlib
import json
import os
from pathlib import Path
import sys

FIELDS = {
    "reason": "CHECK_RETRY_REASON",
    "changed_condition": "CHECK_RETRY_CHANGED_CONDITION",
    "expected_observation": "CHECK_RETRY_EXPECTED_OBSERVATION",
}


def identity(attempt):
    digest = hashlib.sha256()
    for name in ("command", "sources-before.json"):
        with (attempt / name).open("rb") as stream:
            digest.update(hashlib.file_digest(stream, "sha256").digest())
    return digest.hexdigest()


def register(attempt, key):
    # The caller holds this identity's flock until its final result is on disk.
    state = attempt.parent.parent / "check-locks" / (key + ".json")
    if state.exists():
        lineage = json.loads(state.read_text())
    else:
        # Include completed evidence created before retry metadata was recorded.
        previous = sorted(
            (p for p in attempt.parent.iterdir() if (p / "result").is_file()
             and (p / "command").is_file() and (p / "sources-before.json").is_file()
             and (p / "command").read_bytes() == (attempt / "command").read_bytes()
             and identity(p) == key),
            key=lambda p: ((p / "result").stat().st_mtime_ns, p.name),
        )
        lineage = {"first": previous[0].name, "last": previous[-1].name} if previous else {}
    last = lineage.get("last")
    metadata = {"identity": key, "first": lineage.get("first", attempt.name), "previous": last}
    if last:
        result = attempt.parent / last / "result"
        prior = dict(line.split("=", 1) for line in result.read_text().splitlines()) if result.exists() else {}
        if any(prior.get(k) != v for k, v in {"command": "0", "log": "0", "snapshot": "0", "sources": "unchanged"}.items()):
            metadata.update({field: os.environ.get(variable, "").strip() for field, variable in FIELDS.items()})
            missing = [variable for field, variable in FIELDS.items() if not metadata[field]]
            if missing:
                metadata["disposition"] = "not_executed"
                (attempt / "retry.json").write_text(json.dumps(metadata, indent=2) + "\n")
                print(f"Previous evidence: {result.parent}. Retry requires " + ", ".join(missing), file=sys.stderr)
                return 2
    metadata["disposition"] = "executed"
    (attempt / "retry.json").write_text(json.dumps(metadata, indent=2) + "\n")
    temp = state.with_suffix(".tmp")
    temp.write_text(json.dumps({"first": metadata["first"], "last": attempt.name}) + "\n")
    temp.replace(state)
    return 0


if __name__ == "__main__":
    attempt = Path(sys.argv[2])
    if sys.argv[1] == "identity":
        print(identity(attempt))
    else:
        sys.exit(register(attempt, sys.argv[3]))
