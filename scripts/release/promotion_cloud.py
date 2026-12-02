"""Cloud Run conditional writes and scoped reads for the promotion build."""
import json
from pathlib import Path
import subprocess
import time
from urllib.error import HTTPError
from urllib.request import Request, urlopen


ROOT = Path(__file__).resolve().parents[2]


def gcloud(project, *args):
    return subprocess.check_output(
        ["bash", str(ROOT / "scripts/tooling/gcloud.sh"), *args, "--project=" + project, "--quiet"],
        text=True).strip()


class UncertainOperation(RuntimeError):
    """An accepted or ambiguous write might still finish. Retain the service lock."""


class Cloud:
    def __init__(self, project, region, service):
        self.project = project
        self.region = region
        self.service = service
        self.name = f"projects/{project}/locations/{region}/services/{service}"
        self.job = service + "-delivery"
        self.log_scope = []

    def read(self, *args):
        return json.loads(gcloud(self.project, *args, "--format=json"))

    def run_api(self, path, data=None):
        token = gcloud(self.project, "auth", "print-access-token")
        url = "https://run.googleapis.com/v2/" + path
        request = Request(url, headers={"Authorization": "Bearer " + token})
        if data is not None:
            request.method = "PATCH"
            request.add_header("Content-Type", "application/json")
            request.data = json.dumps(data).encode()
        with urlopen(request, timeout=20) as response:
            return json.load(response)

    def service_state(self):
        obj = self.run_api(self.name)
        if (obj["name"] != self.name or not obj["etag"] or obj.get("reconciling")
                or obj["observedGeneration"] != obj["generation"]
                or obj["terminalCondition"]["state"] != "CONDITION_SUCCEEDED"):
            raise ValueError("Cloud Run service is not reconciled")
        return obj

    def update(self, state, field, value):
        # Bind each write to the exact service generation used to validate its traffic/template.
        try:
            op = self.run_api(self.name + "?updateMask=" + field,
                              {"name": self.name, "etag": state["etag"], field: value})
        except HTTPError as error:
            if error.code < 500 and error.code != 408:
                raise
            raise UncertainOperation("Uncertain Cloud Run update") from error
        except Exception as error:
            raise UncertainOperation("No Cloud Run mutation receipt") from error
        if not op.get("done") and not op.get("name", "").startswith(self.name.rsplit("/services/", 1)[0] + "/operations/"):
            raise UncertainOperation("Unrecognized Cloud Run operation receipt")
        print("Cloud Run operation:", op.get("name"), "field:", field, flush=True)
        deadline = time.monotonic() + 300
        while not op.get("done"):
            if time.monotonic() >= deadline:
                raise UncertainOperation("Cloud Run operation still pending: " + op["name"])
            time.sleep(2)
            try:
                op = self.run_api(op["name"])
            except HTTPError as error:
                if error.code == 429 or error.code >= 500:
                    continue
                raise UncertainOperation("Cannot confirm operation: " + op["name"]) from error
            except OSError:
                continue
        if "error" in op:
            raise RuntimeError(f"Cloud Run operation {op['name']} failed: {op['error']}")

    def revision(self, name):
        return self.read("run", "revisions", "describe", name, "--region=" + self.region)

    def schedule(self):
        return self.read("scheduler", "jobs", "describe", self.job, "--location=" + self.region)

    def set_schedule(self, action):
        # Scheduler actions are synchronous. A lost mutation response is ambiguous.
        token = gcloud(self.project, "auth", "print-access-token")
        parent = f"projects/{self.project}/locations/{self.region}"
        url = f"https://cloudscheduler.googleapis.com/v1/{parent}/jobs/{self.job}:{action}"
        request = Request(url, data=b"{}", headers={"Authorization": "Bearer " + token,
                                                    "Content-Type": "application/json"})
        try:
            with urlopen(request, timeout=20) as response:
                json.load(response)
        except HTTPError as error:
            if error.code < 500 and error.code != 408:
                raise
            raise UncertainOperation("Uncertain Scheduler action: " + action) from error
        except Exception as error:
            raise UncertainOperation("No Scheduler mutation receipt: " + action) from error

    def logs(self, condition):
        return json.loads(gcloud(self.project, "logging", "read", condition, *self.log_scope, "--limit=20",
                                 "--format=json(timestamp,insertId,httpRequest.status,jsonPayload.status,severity)"))
