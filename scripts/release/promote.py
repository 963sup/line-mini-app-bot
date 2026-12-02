"""Prepare or activate one previously accepted immutable Cloud Run candidate."""
from copy import deepcopy
from datetime import datetime, timezone
import hashlib
import json
import time
from urllib.request import Request

from promotion_cloud import UncertainOperation
from revision_gate import check_revision, check_traffic, env, execution_config
from verify_candidate import expect_status, smoke_test_miniapp_url, smoke_test_tagged_candidate


class RollbackFailed(RuntimeError):
    pass


def verify_schedule(job, url, email, state):
    target = job.get("httpTarget", {})
    oidc = target.get("oidcToken", {})
    retry = job.get("retryConfig", {})
    if (not email or job.get("state") != state or job.get("schedule") != "* * * * *"
            or job.get("timeZone") not in ("Etc/UTC", "UTC")
            or target.get("httpMethod") != "POST" or target.get("uri") != url
            or oidc.get("serviceAccountEmail") != email or oidc.get("audience") != url
            or target.get("body") or target.get("oauthToken")
            or retry.get("retryCount", 0) != 0 or retry.get("maxRetryDuration", "0s") != "0s"
            or not 95 <= int(job["attemptDeadline"].removesuffix("s")) <= 180):
        raise ValueError("Unexpected scheduler state, identity, destination or delivery policy")


def check_previous(revision, candidate, account):
    role = env(revision).get("RUNTIME_EXECUTION_ROLE")
    old, new = env(revision), env(candidate)
    for key in ("GOOGLE_CLOUD_PROJECT", "FIRESTORE_DATABASE_ID", "LINE_MESSAGING_API_CHANNEL_ID",
                "SUMMARY_TASK_URL", "SUMMARY_TASK_QUEUE", "SUMMARY_TASK_SERVICE_ACCOUNT", "OBJECT_QUANTITY_PUBSUB_TOPIC"):
        if old.get(key, "") != new.get(key, ""):
            raise ValueError(f"Worker destination differs across rollback window: {key}")
    if role == "serving" and old.get("DELIVERY_SCHEDULER_ACCOUNT") == account:
        return
    # This is the single inspected pre-boundary rollback target. It has no
    # quantity publisher. Its summary recovery and the new worker share the
    # same Firestore lease and persisted LINE retry key during request drain.
    if (role is not None or revision["metadata"]["name"] != "line-mini-app-bot-00365-qip"
            or revision["status"]["imageDigest"].split("@")[-1] !=
            "sha256:5df76a6851f02bf1a281d796bdbcc90ae069d672b8b7012149a1093313445ae4"
            or env(revision).get("OBJECT_QUANTITY_PUBSUB_TOPIC") or env(candidate).get("OBJECT_QUANTITY_PUBSUB_TOPIC")):
        raise ValueError("Unverified legacy worker or rollback target")


def routes(state, key):
    rows = state[key]
    if any(not row.get("revision") or row.get("type") == "TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST" for row in rows):
        raise ValueError("Release requires pinned traffic and tags")
    return [{"revisionName": row["revision"], "percent": row.get("percent", 0),
             "tag": row.get("tag"), "url": row.get("uri")} for row in rows]


def preparation_receipt(service, job):
    fields = ("name", "state", "schedule", "timeZone", "httpTarget", "retryConfig", "attemptDeadline", "userUpdateTime")
    payload = json.dumps({k: job.get(k) for k in fields}, sort_keys=True, separators=(",", ":")).encode()
    return {"serviceETag": service["etag"], "schedulerSHA256": hashlib.sha256(payload).hexdigest()}


def timestamp(value):
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def delivery_receipt(cloud, serving, url, since, email):
    boundary = since.isoformat()
    job = cloud.name.rsplit("/services/", 1)[0] + "/jobs/" + cloud.job
    scheduler = (f'resource.type="cloud_scheduler_job" AND resource.labels.location="{cloud.region}" '
                 f'AND resource.labels.job_id="{cloud.job}" AND jsonPayload.jobName="{job}" '
                 f'AND jsonPayload."@type"="type.googleapis.com/google.cloud.scheduler.logging.AttemptFinished" '
                 f'AND jsonPayload.url="{url}" AND timestamp>="{boundary}"')
    app = (f'resource.type="cloud_run_revision" AND resource.labels.location="{cloud.region}" '
           f'AND resource.labels.service_name="{cloud.service}" AND resource.labels.revision_name="{serving}" '
           f'AND httpRequest.requestUrl="{url}" AND httpRequest.requestMethod="POST" '
           f'AND httpRequest.userAgent="Google-Cloud-Scheduler" AND httpRequest.status=204 AND timestamp>="{boundary}"')
    deadline = time.monotonic() + 120
    while True:
        details = cloud.schedule()
        verify_schedule(details, url, email, "ENABLED")
        if details.get("lastAttemptTime") and timestamp(details["lastAttemptTime"]) >= since and not details.get("status", {}).get("code"):
            for finish in cloud.logs(scheduler):
                http = finish.get("httpRequest", {}).get("status")
                if (finish.get("severity") != "INFO" or http not in (None, 204)
                        or finish.get("jsonPayload", {}).get("status") not in (None, "", "OK")):
                    continue
                for response in cloud.logs(app):
                    seconds = (timestamp(finish["timestamp"]) - timestamp(response["timestamp"])).total_seconds()
                    if (finish.get("insertId") and response.get("insertId") and response.get("httpRequest", {}).get("status") == 204
                            and timestamp(response["timestamp"]) >= since and 0 <= seconds <= int(details["attemptDeadline"][:-1]) + 2):
                        print(json.dumps({"scheduler": finish, "application": response, "revision": serving,
                                          "job": job, "url": url}), flush=True)
                        return
        if time.monotonic() >= deadline:
            raise TimeoutError("No fresh Scheduler completion and serving HTTP 204 within two minutes")
        time.sleep(5)


class Promotion:
    def __init__(self, cloud, candidate, tag, previous, previous_digest, image, sha, account, liff, verify_source):
        self.cloud = cloud
        self.candidate = candidate
        self.serving = cloud.service + "-p" + tag[1:]
        self.previous = previous
        self.previous_digest = previous_digest
        self.tag = tag
        self.image = image
        self.sha = sha
        self.account = account
        self.liff = liff
        self.verify_source = verify_source
        self.rollback_verified = False

    def traffic(self, state, active, keep_tag=True):
        before = list(self.other_tags) + [{"revisionName": self.previous, "percent": 100}]
        if keep_tag:
            before.append({"revisionName": self.candidate, "tag": self.tag})
        for key in ("traffic", "trafficStatuses"):
            check_traffic(before, routes(state, key), self.candidate, self.tag, active)

    def schedule(self, state):
        verify_schedule(self.cloud.schedule(), self.url + "/internal/delivery", self.account, state)

    def check_serving(self):
        revision = self.cloud.revision(self.serving)
        check_revision(revision, self.serving, self.image, self.sha, "serving")
        if (env(revision).get("DELIVERY_SCHEDULER_ACCOUNT") != self.account
                or execution_config(self.snapshot, self.account) != execution_config(revision, self.account)):
            raise ValueError("Serving config differs outside the two approved literal bindings")

    def check_http(self, forward):
        smoke_test_miniapp_url(self.url, self.liff)
        legacy = env(self.rollback).get("RUNTIME_EXECUTION_ROLE") is None
        expect_status(Request(self.url + "/internal/delivery", data=b"", method="POST"),
                      404 if legacy and not forward else 401)

    def set_traffic(self, state, target, keep_tag):
        traffic = [{"type": "TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION", "revision": target, "percent": 100}]
        tags = [(row["tag"], row["revisionName"]) for row in self.other_tags]
        if keep_tag:
            tags.append((self.tag, self.candidate))
        traffic.extend({"type": "TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION", "revision": rev, "tag": tag}
                       for tag, rev in tags)
        self.cloud.update(state, "traffic", traffic)

    def prepare(self, state):
        template = deepcopy(state["template"])
        if template["revision"] != self.candidate or template["labels"].get("commit-sha") != self.sha:
            raise ValueError("Live revision template no longer belongs to the candidate")
        container, = template["containers"]
        if container["image"] != self.image:
            raise ValueError("Template does not pin the accepted digest")
        values = {"DELIVERY_SCHEDULER_ACCOUNT": self.account, "RUNTIME_EXECUTION_ROLE": "serving"}
        for name, value in values.items():
            binding, = [item for item in container["env"] if item["name"] == name]
            if "valueSource" in binding or binding.get("value", "") != env(self.snapshot).get(name):
                raise ValueError("Candidate environment drift: " + name)
            binding["value"] = value
        template["revision"] = self.serving
        self.cloud.update(state, "template", template)

    def restore(self):
        status = self.cloud.schedule()
        state = status["state"]
        verify_schedule(status, self.url + "/internal/delivery", self.account, state)
        if state == "ENABLED":
            self.cloud.set_schedule("pause")
        self.schedule("PAUSED")
        service = self.cloud.service_state()
        if service["template"]["revision"] != self.serving:
            raise ValueError("Serving template changed outside this release")
        tagged = any(t.get("tag") == self.tag for t in service["trafficStatuses"])
        active, = [t["revision"] for t in service["trafficStatuses"] if t.get("percent") == 100]
        if active not in (self.previous, self.serving):
            raise ValueError("Traffic changed outside this release")
        self.traffic(service, active, tagged)
        if active != self.previous or not tagged:
            self.set_traffic(service, self.previous, True)
        self.traffic(self.cloud.service_state(), self.previous)
        self.check_http(False)
        self.schedule("PAUSED")

    def execute(self, stage, verify_only=False, prepared=None):
        if stage not in ("prepare", "activate"):
            raise ValueError("Expected prepare or activate")
        self.verify_source()
        service = self.cloud.service_state()
        self.snapshot = self.cloud.revision(self.candidate)
        self.rollback = self.cloud.revision(self.previous)
        check_revision(self.snapshot, self.candidate, self.image, self.sha, "candidate")
        if (self.rollback["metadata"]["name"] != self.previous
                or self.rollback["status"]["imageDigest"].split("@")[-1] != self.previous_digest
                or not any(c["type"] == "Ready" and c["status"] == "True" for c in self.rollback["status"]["conditions"])):
            raise ValueError("Rollback revision differs from its approved identity")
        check_previous(self.rollback, self.snapshot, self.account)
        config = env(self.snapshot)
        self.url = service["uri"]
        if (config.get("SUMMARY_TASK_URL") != self.url + "/internal/summary"
                or config.get("LINE_MINI_APP_ENV") != "published"
                or config.get("LINE_MINI_APP_PUBLISHED_LIFF_ID") != self.liff
                or self.account in (self.snapshot["spec"]["serviceAccountName"], config.get("SUMMARY_TASK_SERVICE_ACCOUNT"))
                or config.get("DELIVERY_SCHEDULER_ACCOUNT") not in ("", self.account)):
            raise ValueError("Unexpected published profile, worker destination or scheduler identity")
        self.other_tags = [r for r in routes(service, "trafficStatuses") if r.get("tag") and r["tag"] != self.tag]
        for target in self.other_tags:
            if env(self.cloud.revision(target["revisionName"])).get("RUNTIME_EXECUTION_ROLE") != "candidate":
                raise ValueError("Addressable full-role or legacy revision")
        if not any(t.get("tag") == self.tag for t in service["trafficStatuses"]):
            # Completed activation may be retried. Only verify the already live state.
            if stage != "activate":
                raise ValueError("Missing candidate tag")
            self.traffic(service, self.serving, False)
            self.check_serving()
            self.check_http(True)
            self.observe_delivery(datetime.now(timezone.utc))
            return
        if prepared is not None and preparation_receipt(service, self.cloud.schedule()) != prepared:
            raise ValueError("Control plane changed since the approved preparation")
        if verify_only:
            raise ValueError("Preparation lock missing; activation requires a new preparation")
        self.traffic(service, self.previous)
        # Check the URL and immutable role before making any request to a tag.
        smoke_test_tagged_candidate({"status": {"traffic": routes(service, "trafficStatuses")}}, self.tag, self.liff)
        self.schedule("PAUSED")
        create = service["template"]["revision"] != self.serving
        if create and stage != "prepare":
            raise ValueError("Serving revision must first pass a separate preparation")
        if create:
            self.prepare(service)
        try:
            self.check_serving()
            service = self.cloud.service_state()
            self.traffic(service, self.previous)
            if service["template"]["revision"] != self.serving:
                raise ValueError("Unexpected serving template")
            self.schedule("PAUSED")
        except Exception as error:
            if create:
                raise UncertainOperation("Serving preparation postconditions unverified") from error
            raise
        if stage == "prepare":
            self.verify_source()
            return preparation_receipt(service, self.cloud.schedule())
        self.verify_source()
        try:
            self.set_traffic(service, self.serving, True)
            self.traffic(self.cloud.service_state(), self.serving)
            self.check_http(True)
            self.traffic(self.cloud.service_state(), self.serving)
            self.schedule("PAUSED")
            since = datetime.now(timezone.utc)
            self.cloud.set_schedule("resume")
            self.observe_delivery(since)
            self.verify_source()
            service = self.cloud.service_state()
            self.traffic(service, self.serving)
            self.set_traffic(service, self.serving, False)
            self.traffic(self.cloud.service_state(), self.serving, False)
            self.schedule("ENABLED")
        except UncertainOperation:
            # Stop known enabled dispatch while the operator reconciles any outstanding LRO.
            # A lost resume receipt can still arrive later, so retain the generation even if PAUSED.
            try:
                status = self.cloud.schedule()
                if status.get("state") == "ENABLED":
                    verify_schedule(status, self.url + "/internal/delivery", self.account, "ENABLED")
                    self.cloud.set_schedule("pause")
                    self.schedule("PAUSED")
            except Exception as error:
                raise RollbackFailed("Uncertain operation and unverified scheduler pause") from error
            raise
        except Exception:
            try:
                self.restore()
                self.rollback_verified = True
            except Exception as error:
                raise RollbackFailed("Rollback unverified; retain the release lock") from error
            raise

    def observe_delivery(self, since):
        delivery_receipt(self.cloud, self.serving, self.url + "/internal/delivery", since, self.account)
