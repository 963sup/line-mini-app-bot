"""Switch a verified service and its navigation together, then retire old menus."""
import json
from pathlib import Path
import subprocess
import sys

from verify_candidate import verify_url


class RollbackFailed(RuntimeError):
    pass


def publish(update_menu, sync, switch, check, restore_menu, cleanup):
    try:
        update_menu()
        sync()
        switch(True)
        check(True)
    except Exception:
        # Restore the prior immutable publisher configuration, including secret versions.
        try:
            try:
                switch(False)
                check(False)
            finally:
                restore_menu()
                sync()
        except Exception as recovery_error:
            raise RollbackFailed("Rollback incomplete") from recovery_error
        print("Rollback verified: previous traffic and navigation restored.", flush=True)
        raise
    # The new service is healthy. A cleanup failure must leave its entries live.
    try:
        cleanup()
    except Exception:
        print("Candidate live and verified; obsolete menu cleanup pending.", flush=True)
        raise
    print("Candidate live; navigation verified.", flush=True)


def main(project, region, service, allow_cleanup, expected_liff, *update_args):
    scope = [f"--project={project}", f"--region={region}"]
    workspace = Path("/workspace")
    job = "line-navigation-publisher"

    def run(*args):
        return subprocess.check_output(["gcloud", *args, *scope], text=True).strip()

    def describe():
        return json.loads(run("run", "services", "describe", service, "--format=json"))["status"]

    def active(status):
        (revision,) = [t["revisionName"] for t in status["traffic"] if t.get("percent") == 100]
        return revision

    previous = active(json.loads((workspace / "prior-service.json").read_text())["status"])
    candidate = (workspace / "candidate-revision").read_text().strip()
    image = (workspace / "release-image").read_text().strip()
    tag = (workspace / "candidate-tag").read_text().strip()
    saved = workspace / "prior-job.yaml"
    saved.write_text(run("run", "jobs", "describe", job, "--format=export"))
    image_field = "--format=value(spec.template.spec.template.spec.containers[0].image)"
    prior_image = run("run", "revisions", "describe", previous, "--format=value(status.imageDigest)")
    if active(describe()) != previous or run("run", "jobs", "describe", job, image_field) != prior_image:
        raise ValueError("Live service and previous menu publisher do not match rollback baseline")

    def update_menu():
        run(*update_args, f"--image={image}")
        if run("run", "jobs", "describe", job, image_field) != image:
            raise ValueError("Publisher digest mismatch")

    def sync(reset=False):
        run("run", "jobs", "execute", job, "--wait", "--quiet",
            "--update-env-vars=LINE_RICH_MENU_RESET_ALLOWED=" + str(reset).lower())

    def switch(forward):
        revision = candidate if forward else previous
        run("run", "services", "update-traffic", service, f"--to-revisions={revision}=100", "--quiet")

    def check(forward):
        status = describe()
        if active(status) != (candidate if forward else previous):
            raise ValueError("Live traffic readback mismatch")
        verify_url(status["url"], expected_liff)

    def restore_menu():
        run("run", "jobs", "replace", str(saved), "--quiet")

    try:
        publish(update_menu, sync, switch, check, restore_menu,
                lambda: sync(True) if allow_cleanup == "true" else None)
    except RollbackFailed:
        (workspace / "rollback-incomplete").touch()
        raise
    run("run", "services", "update-traffic", service, f"--remove-tags={tag}", "--quiet")


if __name__ == "__main__":
    main(*sys.argv[1:])
