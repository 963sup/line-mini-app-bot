"""Promote a verified Cloud Run revision and restore traffic if verification fails."""
import json
from pathlib import Path
import subprocess
import sys

from verify_candidate import smoke_test_miniapp_url


class RollbackFailed(RuntimeError):
    pass


def publish(switch, check):
    try:
        switch(True)
        check(True)
    except Exception:
        try:
            switch(False)
            check(False)
        except Exception as recovery_error:
            raise RollbackFailed("Rollback incomplete") from recovery_error
        print("Rollback verified: previous traffic restored.", flush=True)
        raise
    print("Candidate live and verified.", flush=True)


def main(project, region, service, expected_liff):
    scope = [f"--project={project}", f"--region={region}"]
    workspace = Path(__file__).resolve().parents[2] / ".artifacts" / "release"

    def run(*args):
        return subprocess.check_output(["gcloud", *args, *scope], text=True).strip()

    def describe():
        return json.loads(run("run", "services", "describe", service, "--format=json"))["status"]

    def active(status):
        (revision,) = [t["revisionName"] for t in status["traffic"] if t.get("percent") == 100]
        return revision

    previous = active(json.loads((workspace / "prior-service.json").read_text())["status"])
    candidate = (workspace / "candidate-revision").read_text().strip()
    tag = (workspace / "candidate-tag").read_text().strip()
    if active(describe()) != previous:
        raise ValueError("Live service no longer matches rollback baseline")

    def switch(forward):
        revision = candidate if forward else previous
        run("run", "services", "update-traffic", service, f"--to-revisions={revision}=100", "--quiet")

    def check(forward):
        status = describe()
        if active(status) != (candidate if forward else previous):
            raise ValueError("Live traffic readback mismatch")
        smoke_test_miniapp_url(status["url"], expected_liff)

    try:
        publish(switch, check)
    except RollbackFailed:
        (workspace / "rollback-incomplete").touch()
        raise
    run("run", "services", "update-traffic", service, f"--remove-tags={tag}", "--quiet")


if __name__ == "__main__":
    main(*sys.argv[1:])
