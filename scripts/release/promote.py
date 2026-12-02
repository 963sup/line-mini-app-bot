"""Promote a verified Cloud Run revision and restore traffic if verification fails."""
import json
from pathlib import Path
import subprocess
import sys

from revision_gate import check_revision, check_traffic, env, execution_config
from check_release import verify_main_build_ci
from urllib.request import Request

from verify_candidate import expect_status, smoke_test_miniapp_url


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


def verify_schedule(job, url, email):
    target = job.get("httpTarget", {})
    oidc = target.get("oidcToken", {})
    if (not email or job.get("state") != "ENABLED" or job.get("schedule") != "* * * * *"
            or target.get("httpMethod") != "POST" or target.get("uri") != url
            or oidc.get("serviceAccountEmail") != email or oidc.get("audience") != url
            or not 95 <= int(job["attemptDeadline"].removesuffix("s")) <= 180):
        raise ValueError("Expected enabled, authenticated delivery schedule targeting the canonical service")


def check_previous(revision, candidate):
    role = env(revision).get("RUNTIME_EXECUTION_ROLE")
    old, new = env(revision), env(candidate)
    for key in ("GOOGLE_CLOUD_PROJECT", "FIRESTORE_DATABASE_ID", "LINE_MESSAGING_API_CHANNEL_ID",
                "SUMMARY_TASK_URL", "SUMMARY_TASK_QUEUE", "SUMMARY_TASK_SERVICE_ACCOUNT", "OBJECT_QUANTITY_PUBSUB_TOPIC"):
        if old.get(key, "") != new.get(key, ""):
            raise ValueError(f"Worker destination differs across rollback window: {key}")
    if role == "serving" and old.get("DELIVERY_SCHEDULER_ACCOUNT") == new.get("DELIVERY_SCHEDULER_ACCOUNT"):
        return
    # This is the single inspected pre-boundary rollback target. It has no
    # quantity publisher. Its summary recovery and the new worker share the
    # same Firestore lease and persisted LINE retry key during request drain.
    if (role is not None or revision["metadata"]["name"] != "line-mini-app-bot-00365-qip"
            or revision["status"]["imageDigest"].split("@")[-1] !=
            "sha256:5df76a6851f02bf1a281d796bdbcc90ae069d672b8b7012149a1093313445ae4"
            or env(revision).get("OBJECT_QUANTITY_PUBSUB_TOPIC") or env(candidate).get("OBJECT_QUANTITY_PUBSUB_TOPIC")):
        raise ValueError("Unverified legacy worker or rollback target")


def main(project, region, service, expected_liff, workspace=None):
    scope = [f"--project={project}", f"--region={region}"]
    workspace = workspace or Path(__file__).resolve().parents[2] / ".artifacts" / "release"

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

    snapshot = json.loads((workspace / "candidate.json").read_text())
    image = (workspace / "release-image").read_text().strip()
    build_id, sha = (workspace / "release-owner").read_text().split()
    prior_status = json.loads((workspace / "prior-service.json").read_text())["status"]

    def revision(name):
        return json.loads(run("run", "revisions", "describe", name, "--format=json"))

    previous_snapshot = revision(previous)
    check_previous(previous_snapshot, snapshot)
    # Requests to an old tagged full-role revision could outlive a rollback.
    # Preserve tags; any necessary tag retirement is separately authorized.
    for target in prior_status["traffic"]:
        if target.get("tag") and env(revision(target["revisionName"])).get("RUNTIME_EXECUTION_ROLE") != "candidate":
            raise ValueError("Addressable full-role or legacy revision must be reviewed before promotion")
    url = prior_status["url"]
    config = env(snapshot)
    if config["SUMMARY_TASK_URL"] != url + "/internal/summary":
        raise ValueError("Task destination must be the canonical service")
    schedule = json.loads(subprocess.check_output([
        "gcloud", "scheduler", "jobs", "describe", service + "-delivery",
        f"--location={region}", f"--project={project}", "--format=json", "--quiet"], text=True))
    verify_schedule(schedule, url + "/internal/delivery", config["DELIVERY_SCHEDULER_ACCOUNT"])

    suffix = "p" + tag[1:]
    serving = service + "-" + suffix
    run("run", "deploy", service, f"--image={image}", "--no-traffic", f"--revision-suffix={suffix}",
        "--update-env-vars=RUNTIME_EXECUTION_ROLE=serving", "--quiet")
    live_snapshot = revision(serving)
    check_revision(live_snapshot, serving, image, sha, "serving")
    if execution_config(snapshot) != execution_config(live_snapshot):
        raise ValueError("Serving configuration differs from candidate beyond execution role")
    check_traffic(prior_status["traffic"], describe()["traffic"], candidate, tag)
    verify_main_build_ci(sha, json.loads((workspace / "release-build.json").read_text()))
    (workspace / "serving-revision").write_text(serving)
    print(f"Build {build_id} SHA {sha} candidate {candidate} serving {serving} image {image}; "
          "verified configuration delta RUNTIME_EXECUTION_ROLE=candidate -> serving", flush=True)

    def switch(forward):
        target = serving if forward else previous
        run("run", "services", "update-traffic", service, f"--to-revisions={target}=100", "--quiet")

    def check(forward):
        status = describe()
        if active(status) != (serving if forward else previous):
            raise ValueError("Live traffic readback mismatch")
        smoke_test_miniapp_url(status["url"], expected_liff)
        expected_status = 401 if forward or env(previous_snapshot).get("RUNTIME_EXECUTION_ROLE") == "serving" else 404
        expect_status(Request(status["url"] + "/internal/delivery", data=b"", method="POST"), expected_status)
        if any(t.get("tag") == tag for t in status["traffic"]):
            run("run", "services", "update-traffic", service, f"--remove-tags={tag}", "--quiet")
        check_traffic(prior_status["traffic"], describe()["traffic"], candidate, tag, serving if forward else previous)

    try:
        publish(switch, check)
    except RollbackFailed:
        (workspace / "rollback-incomplete").touch()
        raise


if __name__ == "__main__":
    main(*sys.argv[1:])
