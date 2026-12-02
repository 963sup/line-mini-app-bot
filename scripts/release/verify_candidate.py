"""Smoke-test the immutable tagged candidate before updating navigation or traffic."""
import json
import sys
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def smoke_test_tagged_candidate(service, tag, expected_liff_id=None):
    targets = [t for t in service["status"]["traffic"] if t.get("tag") == tag]
    if len(targets) != 1:
        raise ValueError("Expected one candidate traffic tag")
    candidate = targets[0]
    if any(t.get("revisionName") == candidate["revisionName"] and t.get("percent", 0)
           for t in service["status"]["traffic"]):
        raise ValueError("Candidate already receives production traffic")
    smoke_test_miniapp_url(candidate["url"], expected_liff_id)
    # An empty unauthenticated request cannot trigger a production job even
    # if a misconfigured revision has registered the authenticated endpoint.
    for path in ("/internal/delivery", "/internal/summary"):
        expect_status(Request(candidate["url"] + path, data=b"", method="POST"), 404)
    return candidate["revisionName"]


def smoke_test_miniapp_url(url, expected_liff_id=None):
    with urlopen(url + "/api/v1/miniapp/config", timeout=15) as response:
        actual = json.load(response).get("liffId")
        if expected_liff_id and actual != expected_liff_id:
            raise ValueError("Live LIFF ID differs from the configured environment")
        if not actual:
            raise ValueError("Candidate has no LIFF configuration")
    with urlopen(url + "/miniapp/document-recognition", timeout=15) as response:
        if response.status != 200 or "text/html" not in response.headers["Content-Type"]:
            raise ValueError("Candidate cannot serve the Mini App")
    expect_status(url + "/api/v1/me", 401)


def expect_status(request, expected):
    try:
        with urlopen(request, timeout=15):
            raise ValueError(f"Expected HTTP {expected}")
    except HTTPError as error:
        if error.code != expected:
            raise


if __name__ == "__main__":
    source, tag, target, expected_id = sys.argv[1:]
    service = json.loads(Path(source).read_text())
    Path(target).write_text(smoke_test_tagged_candidate(service, tag, expected_id))
