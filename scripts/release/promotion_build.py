"""Entry point for an approval-required Cloud Build that never builds an image."""
import base64
import hashlib
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import subprocess
import uuid
from urllib.error import HTTPError

from check_release import verify_main_build_ci
from promote import Promotion, RollbackFailed
from promotion_cloud import ROOT, Cloud, UncertainOperation, gcloud
from release_lock import change_lock


def approved(build, config):
    approval = build.get("approval", {})
    if (not build.get("buildTriggerId") or not approval.get("config", {}).get("approvalRequired")
            or approval.get("state") != "APPROVED" or approval.get("result", {}).get("decision") != "APPROVED"
            or build["substitutions"].get("TRIGGER_BUILD_CONFIG_PATH") != config):
        raise ValueError("Unverified build approval or configuration: " + config)


def check_acceptance(params, candidate_id, sha, digest, production):
    reference = params.get("_ACCEPTANCE_OBJECT", "")
    inline = params.get("_ACCEPTANCE_RECORD", "")
    if bool(reference) == bool(inline):
        raise ValueError("Pin exactly one acceptance record in the approved build")
    if reference:
        if not re.fullmatch(r"gs://[a-z0-9][a-z0-9._-]+/[A-Za-z0-9/_.-]+#[1-9][0-9]*", reference):
            raise ValueError("Expected a generation-pinned isolated acceptance receipt")
        data = subprocess.check_output(["bash", str(ROOT / "scripts/tooling/gcloud.sh"), "storage", "cat",
                                        reference, "--project=" + production, "--quiet"])
    else:
        data = inline.encode()
    if hashlib.sha256(data).hexdigest() != params["_ACCEPTANCE_SHA256"].removeprefix("sha256:"):
        raise ValueError("Acceptance receipt digest mismatch")
    receipt = json.loads(data)
    project = receipt["testProject"]
    if (not re.fullmatch(r"[a-z][a-z0-9-]{4,28}[a-z0-9]", project) or project == production
            or (receipt["candidateBuild"], receipt["appSHA"], receipt["imageDigest"]) != (candidate_id, sha, digest)):
        raise ValueError("Wrong isolated acceptance subject")
    for case in ("productionAccessDenied", "isolatedTargets", "schedulerOidc", "schedulerDenied",
                 "taskRedelivery", "summaryLeaseAndLineDelivery", "objectClaimTakeover",
                 "pubsubSubscriberDedup", "mixedRevisionRollback", "lineLoginAndMembership"):
        result = receipt["results"][case]
        if result.get("outcome") != "passed" or not isinstance(result.get("evidence"), str) or not result["evidence"].strip():
            raise ValueError("Missing isolated acceptance evidence: " + case)
    print(f"Approved isolated evidence {reference or 'in build approval'} from {project}", flush=True)


def main():
    project, location, build_id = (os.environ[k] for k in ("PROJECT", "BUILD_LOCATION", "OPERATION_BUILD"))
    scope = ["--region=" + location]
    def build(identifier):
        return json.loads(gcloud(project, "builds", "describe", identifier, *scope, "--format=json"))
    tools = build(build_id)
    approved(tools, "cloudbuild-promote.yaml")
    params = tools["substitutions"]
    candidate_id = params["_CANDIDATE_BUILD_ID"]
    source = build(candidate_id)
    approved(source, "cloudbuild.yaml")
    sub = source["substitutions"]
    service, region = sub["_SERVICE"], sub["_REGION"]
    account, stage = params["_SCHEDULER_ACCOUNT"], params["_STAGE"]
    sha = source["sourceProvenance"]["resolvedGitSource"]["revision"]
    tool_sha = tools["sourceProvenance"]["resolvedGitSource"]["revision"]
    if (tools["id"] != build_id or source["id"] != candidate_id or source["status"] != "SUCCESS"
            or stage not in ("prepare", "activate") or sub["_PROMOTE"] != "false" or sub["_MINI_APP_ENV"] != "published"
            or sha != params["_APP_SHA"] or tool_sha != os.environ["TOOL_SHA"]
            or not re.fullmatch(r"sha256:[0-9a-f]{64}", params["_ACCEPTANCE_SHA256"])):
        raise ValueError("Expected approved evidence and a completed Published candidate build")
    def verify_source():
        # Each artifact keeps its own resolved source and CI. Both main checks remain mandatory.
        app_ci = verify_main_build_ci(sha, source)
        tools_ci = verify_main_build_ci(tool_sha, tools)
        print(f"Candidate Build {candidate_id} SHA {sha} CI {app_ci}; promotion Build {build_id} "
              f"tool SHA {tool_sha} CI {tools_ci}; accepted evidence {params['_ACCEPTANCE_SHA256']}", flush=True)
    verify_source()
    image, = source["results"]["images"]
    repo = f"{region}-docker.pkg.dev/{project}/{sub['_ARTIFACT_REPOSITORY']}/{service}"
    if (image["name"] != repo + ":" + candidate_id or image["digest"] != params["_IMAGE_DIGEST"]
            or not re.fullmatch(r"sha256:[0-9a-f]{64}", image["digest"])):
        raise ValueError("Unexpected candidate image")
    digest = repo + "@" + image["digest"]
    check_acceptance(params, candidate_id, sha, image["digest"], project)
    cloud = Cloud(project, region, service)
    view = params.get("_LOG_VIEW")
    if view:
        if not re.fullmatch("projects/" + re.escape(project) + r"/locations/[a-z0-9-]+/buckets/[A-Za-z0-9_.-]+/views/[A-Za-z0-9_.-]+", view):
            raise ValueError("Expected a same-project release log view")
        cloud.log_scope = ["--resource-names=" + view]
    registry = cloud.read("artifacts", "docker", "images", "describe", digest)
    if registry["image_summary"]["fully_qualified_digest"] != digest:
        raise ValueError("Registry digest mismatch")
    if not re.fullmatch(r"[a-z][a-z0-9-]{4,28}[a-z0-9]@" + re.escape(project) + r"\.iam\.gserviceaccount\.com", account):
        raise ValueError("Expected a dedicated same-project Scheduler service account")
    identity = cloud.read("iam", "service-accounts", "describe", account)
    if identity["email"] != account or identity["projectId"] != project or identity.get("disabled"):
        raise ValueError("Disabled or unexpected Scheduler service account")
    if account == tools["serviceAccount"].split("/")[-1] or account == source["serviceAccount"].split("/")[-1]:
        raise ValueError("Scheduler may not act as the release operator")
    tag = "c" + base64.b32encode(uuid.UUID(candidate_id).bytes).decode().rstrip("=").lower()
    candidate, previous = params["_CANDIDATE_REVISION"], params["_ROLLBACK_REVISION"]
    if (candidate == previous or any(not re.fullmatch(re.escape(service) + r"-[a-z0-9-]+", rev)
                                     for rev in (candidate, previous))):
        raise ValueError("Invalid approved candidate or rollback revision")
    previous_digest = params["_ROLLBACK_DIGEST"]
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", previous_digest):
        raise ValueError("Pin the rollback image digest")
    gate = Promotion(cloud, candidate, tag, previous, previous_digest, digest, sha, account,
                     sub["_MINI_APP_PUBLISHED_LIFF_ID"], verify_source)
    workspace = Path(".artifacts") / "promotion" / build_id
    workspace.mkdir(parents=True, exist_ok=False)
    def owner(operation_id):
        return f"{operation_id} {tool_sha}\ncandidate {candidate_id} {sha}\n".encode()
    (workspace / "release-owner").write_bytes(owner(build_id))
    key = f"releases/{project}/{region}/{service}.lock"
    def lock(action, prior=None):
        change_lock(action, sub["_RELEASE_LOCK_BUCKET"], key, workspace,
                    gcloud(project, "auth", "print-access-token"), prior_owner=prior)

    verify_only = False
    receipt = None
    if stage == "prepare":
        lock("acquire")
    else:
        prepared_id = params["_PREPARE_BUILD_ID"]
        prepared = build(prepared_id)
        approved(prepared, "cloudbuild-promote.yaml")
        if (prepared["id"] != prepared_id or prepared["status"] != "SUCCESS"
                or prepared["substitutions"]["_STAGE"] != "prepare"
                or prepared["sourceProvenance"]["resolvedGitSource"] != tools["sourceProvenance"]["resolvedGitSource"]
                or prepared["buildTriggerId"] != tools["buildTriggerId"] or prepared["serviceAccount"] != tools["serviceAccount"]
                or any(prepared["substitutions"].get(k) != v for k, v in params.items()
                       if k.startswith("_") and k not in ("_STAGE", "_PREPARE_BUILD_ID"))):
            raise ValueError("Approved preparation receipt does not match activation")
        marker = "PROMOTION_PREPARED "
        rows = json.loads(gcloud(project, "logging", "read", f'resource.type="build" AND resource.labels.build_id="{prepared_id}" AND textPayload:"{marker.strip()}"',
                                 *cloud.log_scope, "--freshness=30d", "--limit=2", "--format=json(textPayload)"))
        row, = rows
        receipt = json.loads(row["textPayload"].split(marker, 1)[1])
        if not isinstance(receipt, dict) or set(receipt) != {"serviceETag", "schedulerSHA256"}:
            raise ValueError("Invalid immutable preparation receipt")
        try:
            lock("transfer", owner(prepared_id))
        except HTTPError as error:
            if error.code != 404:
                raise
            # Only an already completed activation can be re-verified without its preparation lock.
            lock("acquire")
            verify_only = True
    try:
        ready = gate.execute(stage, verify_only=verify_only, prepared=receipt)
    except (UncertainOperation, RollbackFailed):
        print("Retaining release lock for reconciliation:", key, flush=True)
        raise
    except Exception:
        if stage == "prepare" or verify_only or gate.rollback_verified:
            lock("release")
        else:
            print("Retaining activated preparation lock pending reconciliation:", key, flush=True)
        raise
    print(json.dumps(dict(stage=stage, operation=build_id, toolSHA=tool_sha, build=candidate_id, appSHA=sha,
                          image=digest, candidate=candidate, serving=gate.serving, previous=previous,
                          scheduler=account, verifiedAt=datetime.now(timezone.utc).isoformat())), flush=True)
    if stage == "activate":
        lock("release")
    else:
        print("PROMOTION_PREPARED " + json.dumps(ready), flush=True)
        print("Prepared. Holding release lock until approved activation:", key, flush=True)


if __name__ == "__main__":
    main()
