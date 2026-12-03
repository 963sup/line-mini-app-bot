"""In-memory control plane for staged promotion. No credentials or network."""
from copy import deepcopy
from datetime import datetime, timezone
import base64
from contextlib import ExitStack
import hashlib
import json
import os
import tempfile
import uuid
from pathlib import Path
import sys
import unittest
from unittest.mock import Mock, patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "release"))
from promote import Promotion, RollbackFailed, delivery_receipt
from promotion_build import check_acceptance
from promotion_cloud import Cloud, UncertainOperation


class ControlPlane:
    service = "line-mini-app-bot"
    project = "test-release"
    region = "asia-east1"
    job = service + "-delivery"
    name = f"projects/{project}/locations/{region}/services/{service}"
    candidate = service + "-candidate"
    previous = service + "-previous"
    sha = "a" * 40
    digest = "repo@sha256:" + "1" * 64
    rollback_digest = "sha256:" + "2" * 64
    account = "schedule@test-release.iam.gserviceaccount.com"
    url = "https://service.example"
    tag = "c123"
    serving = service + "-p123"

    def __init__(self):
        self.log_scope = []
        self.events = []
        self.version = 1
        self.traffic = [{"revision": self.previous, "percent": 100}, {"tag": self.tag, "revision": self.candidate}]
        env = {"SUMMARY_TASK_URL": self.url + "/internal/summary", "RUNTIME_EXECUTION_ROLE": "candidate",
               "DELIVERY_SCHEDULER_ACCOUNT": "", "LINE_MINI_APP_ENV": "published", "LINE_MINI_APP_PUBLISHED_LIFF_ID": "liff"}
        container = {"image": self.digest, "command": ["/server"], "env": [{"name": k, "value": v} for k, v in env.items()]}
        self.template = {"revision": self.candidate, "labels": {"commit-sha": self.sha}, "containers": [container]}
        snap = {"metadata": {"name": self.candidate, "labels": {"commit-sha": self.sha}},
                "status": {"imageDigest": self.digest, "conditions": [{"type": "Ready", "status": "True"}]},
                "spec": {"containers": [deepcopy(container)], "serviceAccountName": "runtime"}}
        prev = deepcopy(snap)
        prev["metadata"]["name"] = self.previous
        prev["status"]["imageDigest"] = "repo@" + self.rollback_digest
        previous_env = dict(env, RUNTIME_EXECUTION_ROLE="serving", DELIVERY_SCHEDULER_ACCOUNT=self.account)
        prev["spec"]["containers"][0]["env"] = [{"name": k, "value": v} for k, v in previous_env.items()]
        self.revisions = {self.candidate: snap, self.previous: prev}
        target = self.url + "/internal/delivery"
        self.job_config = {"state": "PAUSED", "schedule": "* * * * *", "timeZone": "Etc/UTC", "attemptDeadline": "95s",
                           "httpTarget": {"uri": target, "httpMethod": "POST", "oidcToken": {
                               "serviceAccountEmail": self.account, "audience": target}}}

    def service_state(self):
        return deepcopy({"name": self.name, "uri": self.url, "etag": self.version, "template": self.template,
                         "traffic": self.traffic, "trafficStatuses": self.traffic})

    def schedule(self):
        return deepcopy(self.job_config)

    def set_schedule(self, action):
        self.events.append(action)
        self.job_config["state"] = {"resume": "ENABLED", "pause": "PAUSED"}[action]

    def revision(self, name):
        return deepcopy(self.revisions[name])

    def update(self, state, field, value):
        if state["etag"] != self.version:
            raise ValueError("Stale etag")
        self.version += 1
        if field == "template":
            self.events.append("prepare")
            self.template = deepcopy(value)
            snap = deepcopy(self.revisions[self.candidate])
            snap["metadata"]["name"] = self.serving
            snap["spec"]["containers"] = value["containers"]
            self.revisions[self.serving] = snap
        else:
            self.traffic = deepcopy(value)
            self.events.append(("traffic", next(x["revision"] for x in value if x.get("percent")), len(value)))


class PromotionTests(unittest.TestCase):
    def setUp(self):
        self.c = c = ControlPlane()
        self.ci = Mock()
        self.g = Promotion(c, c.candidate, c.tag, c.previous, c.rollback_digest, c.digest, c.sha, c.account, "liff", self.ci)
        for method in ("smoke_test_miniapp_url", "smoke_test_tagged_candidate", "expect_status"):
            mock = patch("promote." + method)
            mock.start()
            self.addCleanup(mock.stop)
        self.g.observe_delivery = Mock(side_effect=lambda since: self.c.events.append("204"))

    def prepare(self):
        self.g.execute("prepare")

    def activate(self):
        self.g.execute("activate")

    def test_prepare_retry_activate_and_completed_retry(self):
        c = self.c
        self.prepare()
        self.prepare()
        self.assertEqual(c.events, ["prepare"])
        self.assertEqual(c.schedule()["state"], "PAUSED")
        self.assertFalse(any(t["revision"] == c.serving for t in c.traffic))
        self.activate()
        self.activate()
        self.assertEqual(c.events, ["prepare", ("traffic", c.serving, 2), "resume", "204", ("traffic", c.serving, 1), "204"])
        self.assertEqual(self.ci.call_count, 8)

    def test_changed_etag_or_scheduler_after_preparation(self):
        receipt = self.g.execute("prepare")
        self.c.version += 1
        with self.assertRaisesRegex(ValueError, "since the approved preparation"):
            self.g.execute("activate", prepared=receipt)
        receipt = self.g.execute("prepare")
        self.c.job_config["retryConfig"] = {"minBackoffDuration": "10s"}
        with self.assertRaisesRegex(ValueError, "since the approved preparation"):
            self.g.execute("activate", prepared=receipt)
        self.assertNotIn("resume", self.c.events)

    def test_lost_lock_cannot_authorize_mutation(self):
        self.prepare()
        with self.assertRaisesRegex(ValueError, "lock missing"):
            self.g.execute("activate", verify_only=True)
        self.assertEqual(self.c.events, ["prepare"])

    def test_partial_resume_and_final_tag_cleanup_failure(self):
        self.prepare()
        c = self.c
        update = c.update
        def fail_cleanup(state, field, value):
            if field == "traffic" and len(value) == 1:
                update(state, field, value)
                raise ValueError("tag cleanup failed verification")
            update(state, field, value)
        c.update = fail_cleanup
        with self.assertRaisesRegex(ValueError, "tag cleanup failed verification"):
            self.activate()
        self.assertTrue(self.g.rollback_verified)
        self.assertEqual([r["revision"] for r in c.traffic], [c.previous, c.candidate])
        self.assertEqual(c.schedule()["state"], "PAUSED")

    def test_uncertain_resume_pauses_visible_job_and_retains_lock(self):
        c = self.c
        self.prepare()
        set_schedule = c.set_schedule
        def lost(action):
            set_schedule(action)
            if action == "resume":
                raise UncertainOperation("lost resume reply")
        c.set_schedule = lost
        with self.assertRaisesRegex(UncertainOperation, "lost resume reply"):
            self.activate()
        self.assertEqual(c.schedule()["state"], "PAUSED")
        self.assertNotIn(("traffic", c.previous, 2), c.events)
        self.assertFalse(self.g.rollback_verified)

    def test_activation_requires_prior_preparation(self):
        with self.assertRaisesRegex(ValueError, "separate preparation"):
            self.activate()
        self.assertEqual(self.c.events, [])

    def test_guards_before_prepare(self):
        def bad_tag(c):
            c.traffic.append({"tag":"historic", "revision":c.previous})
        for mutation in [bad_tag, lambda c: c.set_schedule("resume"),
                         lambda c: c.job_config["httpTarget"]["oidcToken"].update(audience="wrong"),
                         lambda c: c.job_config.update(retryConfig={"retryCount": 1}),
                         lambda c: c.job_config.update(timeZone="local"),
                         lambda c: c.job_config["httpTarget"]["oidcToken"].update(serviceAccountEmail="wrong"),
                         lambda c: c.revisions[c.previous]["status"].update(imageDigest="wrong")]:
            with self.subTest(mutation=mutation):
                c = self.c = self.g.cloud = ControlPlane()
                mutation(c)
                with self.assertRaises(ValueError):
                    self.prepare()
                self.assertNotIn("prepare", c.events)

    def test_rollback_requires_serving_role_and_scheduler_identity(self):
        for key in ("RUNTIME_EXECUTION_ROLE", "DELIVERY_SCHEDULER_ACCOUNT"):
            with self.subTest(key=key):
                c = self.g.cloud = ControlPlane()
                container, = c.revisions[c.previous]["spec"]["containers"]
                container["env"] = [binding for binding in container["env"] if binding["name"] != key]
                with self.assertRaisesRegex(ValueError, "Rollback requires"):
                    self.prepare()
                self.assertEqual(c.events, [])

    def test_every_other_runtime_difference_stops_before_traffic(self):
        self.prepare()
        c = self.c
        rev = c.revisions[c.serving]
        for path, value in [("account", "wrong"), ("scheduler", "wrong"), ("role", "wrong"), ("digest", "wrong"),
                            ("secret", "latest"), ("resource", "memory"), ("annotation", "autoscaling.knative.dev/minScale")]:
            with self.subTest(path=path):
                snap = c.revisions[c.serving] = deepcopy(rev)
                entries = snap["spec"]["containers"][0]["env"]
                if path == "account": snap["spec"]["serviceAccountName"] = value
                if path == "scheduler": next(e for e in entries if e["name"] == "DELIVERY_SCHEDULER_ACCOUNT")["value"] = value
                if path == "role": next(e for e in entries if e["name"] == "RUNTIME_EXECUTION_ROLE")["value"] = value
                if path == "digest": snap["status"]["imageDigest"] = value
                if path == "secret": entries.append({"name": "KEY", "valueFrom": {"secretKeyRef": {"name": "key", "key": value}}})
                if path == "resource": snap["spec"]["containers"][0]["resources"] = {"limits": {value: "2Gi"}}
                if path == "annotation": snap["metadata"]["annotations"] = {value: "1"}
                with self.assertRaises(ValueError):
                    self.activate()
                self.assertEqual(c.events, ["prepare"])

    def test_missing_delivery_pauses_then_restores_and_retries(self):
        c = self.c
        self.prepare()
        self.g.observe_delivery.side_effect = TimeoutError("no receipt")
        with self.assertRaisesRegex(TimeoutError, "no receipt"):
            self.activate()
        self.assertEqual(c.events, ["prepare", ("traffic", c.serving, 2), "resume", "pause", ("traffic", c.previous, 2)])
        self.assertEqual(c.schedule()["state"], "PAUSED")
        self.g.observe_delivery.side_effect = None
        self.activate()
        self.assertEqual(c.traffic[0]["revision"], c.serving)

    def test_traffic_smoke_before_scheduler(self):
        self.prepare()
        with patch.object(self.g, "check_http", side_effect=[ValueError("unhealthy"), None]), self.assertRaises(ValueError):
            self.activate()
        self.assertNotIn("resume", self.c.events)
        self.assertEqual(self.c.traffic[0]["revision"], self.c.previous)

    def test_ci_changed_or_concurrent_service_change(self):
        self.prepare()
        self.ci.side_effect = [None, ValueError("main advanced")]
        with self.assertRaisesRegex(ValueError, "main advanced"):
            self.activate()
        def recheck():
            self.c.version += 1
        self.ci.side_effect = recheck
        with self.assertRaisesRegex(ValueError, "Stale etag"):
            self.activate()
        self.assertNotIn("resume", self.c.events)

    def test_unknown_writer_blocks_rollback_and_retains_lock(self):
        self.prepare()
        def drift(since):
            self.c.traffic[0]["revision"] = "third"
            raise RuntimeError("drift")
        self.g.observe_delivery.side_effect = drift
        with self.assertRaises(RollbackFailed):
            self.activate()
        self.assertEqual(self.c.traffic[0]["revision"], "third")
        self.assertEqual(self.c.schedule()["state"], "PAUSED")

    def test_ambiguous_write_does_not_issue_competing_traffic_update(self):
        self.prepare()
        self.c.update = Mock(side_effect=UncertainOperation("lost"))
        with self.assertRaises(UncertainOperation):
            self.activate()
        self.assertEqual(self.c.update.call_count, 1)
        self.assertNotIn("resume", self.c.events)


class EvidenceTests(unittest.TestCase):
    def test_run_update_uses_checked_etag_and_waits_for_lro(self):
        c = Cloud("test-release", "asia-east1", "line-mini-app-bot")
        state = {"etag": "checked-version"}
        operation = c.name.rsplit("/services/", 1)[0] + "/operations/test"
        c.run_api = Mock(side_effect=[{"name": operation}, {"done": True}])
        with patch("promotion_cloud.time.sleep"):
            c.update(state, "traffic", [])
        self.assertEqual(c.run_api.call_args_list[0].args, (c.name + "?updateMask=traffic",
                         {"name": c.name, "etag": "checked-version", "traffic": []}))
        self.assertEqual(c.run_api.call_args_list[1].args, (operation,))
        c.run_api.side_effect = [OSError("lost response")]
        with self.assertRaises(UncertainOperation):
            c.update(state, "traffic", [])

    def test_approved_build_entry_transfers_lock_and_preserves_source_identity(self):
        from promotion_build import main
        c = ControlPlane()
        candidate_id = "f55e0133-fd77-424e-96a8-9b77e3e06ed9"
        tag = "c" + base64.b32encode(uuid.UUID(candidate_id).bytes).decode().rstrip("=").lower()
        c.traffic[1]["tag"] = tag
        c.serving = c.service + "-p" + tag[1:]
        c.digest = f"{c.region}-docker.pkg.dev/{c.project}/registry/{c.service}@sha256:" + "1"*64
        c.template["containers"][0]["image"] = c.digest
        c.revisions[c.candidate]["spec"]["containers"][0]["image"] = c.digest
        c.revisions[c.candidate]["status"]["imageDigest"] = c.digest
        common = {"sourceProvenance":{"resolvedGitSource":{"revision":c.sha}}, "serviceAccount":"accounts/builder",
                  "approval":{"config":{"approvalRequired":True}, "state":"APPROVED", "result":{"decision":"APPROVED"}}}
        source = dict(common, id=candidate_id, status="SUCCESS", buildTriggerId="candidate-trigger",
                      results={"images":[{"name":c.digest.split("@")[0]+":"+candidate_id, "digest":c.digest.split("@")[1]}]},
                      substitutions={"TRIGGER_BUILD_CONFIG_PATH":"cloudbuild.yaml", "_SERVICE":c.service,"_REGION":c.region,
                                     "_PROMOTE":"false","_MINI_APP_ENV":"published","_ARTIFACT_REPOSITORY":"registry",
                                     "_MINI_APP_PUBLISHED_LIFF_ID":"liff","_RELEASE_LOCK_BUCKET":"bucket"})
        params = {"TRIGGER_BUILD_CONFIG_PATH":"cloudbuild-promote.yaml", "_APP_SHA":c.sha, "_CANDIDATE_BUILD_ID":candidate_id,
                  "_SCHEDULER_ACCOUNT":c.account, "_CANDIDATE_REVISION":c.candidate, "_ROLLBACK_REVISION":c.previous,
                  "_IMAGE_DIGEST":c.digest.split("@")[1], "_ROLLBACK_DIGEST":c.rollback_digest,
                  "_ACCEPTANCE_SHA256":"sha256:"+"2"*64, "_STAGE":"prepare", "_PREPARE_BUILD_ID":""}
        prepare = dict(common,id="prep",status="SUCCESS",buildTriggerId="manual",substitutions=params)
        activate = dict(common,id="activate",buildTriggerId="manual",substitutions=dict(params,_STAGE="activate",_PREPARE_BUILD_ID="prep"))
        builds = {candidate_id:source,"prep":prepare,"activate":activate}
        markers = []
        def sdk(project, *args):
            if args[:2] == ("builds","describe"):
                return json.dumps(builds[args[2]])
            if args[:2] == ("logging","read"):
                return json.dumps([{"textPayload": markers[-1]}])
            self.assertEqual(args, ("auth","print-access-token"))
            return "token"
        def read(*args):
            if args[:2] == ("artifacts","docker"):
                return {"image_summary":{"fully_qualified_digest":c.digest}}
            return {"email":c.account,"projectId":c.project}
        c.read = read
        with tempfile.TemporaryDirectory() as temp, ExitStack() as stack:
            old = os.getcwd()
            os.chdir(temp)
            stack.callback(os.chdir,old)
            for path, value in [("promotion_build.Cloud",Mock(return_value=c)),("promotion_build.gcloud",sdk),
                                ("promotion_build.check_acceptance",Mock()),("promotion_build.verify_main_build_ci",Mock()),
                                ("promote.smoke_test_tagged_candidate",Mock()),("promote.smoke_test_miniapp_url",Mock()),
                                ("promote.expect_status",Mock()),("promote.delivery_receipt",Mock())]:
                stack.enter_context(patch(path,value))
            locks = stack.enter_context(patch("promotion_build.change_lock"))
            stack.enter_context(patch("builtins.print",side_effect=lambda *args,**kwargs: markers.append(args[0])
                                      if isinstance(args[0],str) and args[0].startswith("PROMOTION_PREPARED ") else None))
            stack.enter_context(patch.dict(os.environ,dict(PROJECT=c.project,BUILD_LOCATION="global",TOOL_SHA=c.sha,OPERATION_BUILD="prep")))
            main()
            self.assertEqual([v.args[0] for v in locks.call_args_list], ["acquire"])
            self.assertEqual(c.traffic[0]["revision"],c.previous)
            os.environ["OPERATION_BUILD"]="activate"
            main()
            self.assertEqual([v.args[0] for v in locks.call_args_list], ["acquire","transfer","release"])
            self.assertIn(b"prep ",locks.call_args_list[1].kwargs["prior_owner"])
            self.assertEqual(c.traffic[0]["revision"],c.serving)

    def test_scheduler_and_application_receipts_are_both_required(self):
        c = ControlPlane()
        now = datetime.now(timezone.utc)
        c.job_config.update(state="ENABLED", lastAttemptTime=now.isoformat())
        finish = {"timestamp": now.isoformat(), "insertId": "scheduler", "severity": "INFO"}
        app = {"timestamp": now.isoformat(), "insertId": "run", "httpRequest": {"status": 204}}
        for scheduler, application, success in [([finish], [app], True), ([], [app], False),
                ([finish], [], False), ([dict(finish, severity="ERROR")], [app], False)]:
            c.logs = Mock(side_effect=lambda query: scheduler if "AttemptFinished" in query else application)
            with patch("promote.time.monotonic", side_effect=[0, 121]):
                if success:
                    delivery_receipt(c, c.serving, c.url + "/internal/delivery", now, c.account)
                    self.assertIn('httpRequest.status=204', c.logs.call_args.args[0])
                else:
                    with self.assertRaises(TimeoutError):
                        delivery_receipt(c, c.serving, c.url + "/internal/delivery", now, c.account)

    def test_inline_receipt_is_bound_to_approval_and_needs_no_storage_permission(self):
        record = json.dumps({"testProject": "production", "candidateBuild": "b", "appSHA": "s", "imageDigest": "d"})
        params = {"_ACCEPTANCE_RECORD": record, "_ACCEPTANCE_SHA256": "sha256:" + hashlib.sha256(record.encode()).hexdigest()}
        with patch("promotion_build.subprocess.check_output") as storage, self.assertRaisesRegex(ValueError, "subject"):
            check_acceptance(params, "b", "s", "d", "production")
        storage.assert_not_called()
        with self.assertRaisesRegex(ValueError, "exactly one"):
            check_acceptance(dict(params, _ACCEPTANCE_OBJECT="gs://bucket/record#1"), "b", "s", "d", "production")

    def test_acceptance_file_must_match_approval_and_candidate(self):
        record = {"testProject":"test-release", "appSHA":"sha", "candidateBuild":"build", "imageDigest":"digest",
                  "results": {k: {"outcome":"passed", "evidence":"isolated run receipt"} for k in
                              ("productionAccessDenied","isolatedTargets","schedulerOidc","schedulerDenied","taskRedelivery",
                               "summaryLeaseAndLineDelivery","objectClaimTakeover","pubsubSubscriberDedup","mixedRevisionRollback","lineLoginAndMembership")}}
        params = {"_ACCEPTANCE_OBJECT":"gs://evidence-bucket/acceptance.json#15"}
        for case in ("valid","hash","production","wrong image","incomplete"):
            item = deepcopy(record)
            if case == "production": item["testProject"] = "production"
            if case == "wrong image": item["imageDigest"] = "other"
            if case == "incomplete": item["results"]["schedulerOidc"]["outcome"] = "pending"
            raw = json.dumps(item).encode()
            params["_ACCEPTANCE_SHA256"] = "invalid" if case == "hash" else "sha256:" + hashlib.sha256(raw).hexdigest()
            with self.subTest(case=case), patch("promotion_build.subprocess.check_output", return_value=raw):
                if case == "valid":
                    check_acceptance(params, "build", "sha", "digest", "production")
                else:
                    with self.assertRaises(ValueError):
                        check_acceptance(params, "build", "sha", "digest", "production")
