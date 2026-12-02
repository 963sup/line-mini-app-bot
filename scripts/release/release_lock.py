"""Acquire or release one Cloud Storage object without listing its bucket."""
import json
import subprocess
import sys
from pathlib import Path
from urllib.parse import quote, urlencode
from urllib.request import Request, urlopen


def change_lock(action, bucket, name, workspace, token, send=urlopen, prior_owner=None):
    bucket = quote(bucket, safe="")
    generation_file = workspace / "lock-generation"
    headers = {"Authorization": "Bearer " + token}
    object_url = f"https://storage.googleapis.com/storage/v1/b/{bucket}/o/{quote(name, safe='')}"
    if action in ("acquire", "transfer"):
        expected = "0"
        if action == "transfer":
            if not prior_owner:
                raise ValueError("Expected an approved preparation owner")
            with send(Request(object_url + "?fields=generation,name", headers=headers), timeout=30) as response:
                current = json.load(response)
            expected = current["generation"]
            if current["name"] != name or not expected.isascii() or not expected.isdecimal() or int(expected) <= 0:
                raise ValueError("Invalid preparation lock metadata")
            media = Request(object_url + "?" + urlencode({"generation": expected, "alt": "media"}), headers=headers)
            with send(media, timeout=30) as response:
                if response.read() != prior_owner:
                    raise ValueError("Another operation owns the release lock")
        query = urlencode({"uploadType": "media", "name": name, "ifGenerationMatch": expected})
        url = f"https://storage.googleapis.com/upload/storage/v1/b/{bucket}/o?{query}"
        headers["Content-Type"] = "text/plain"
        request = Request(url, data=(workspace / "release-owner").read_bytes(), headers=headers)
        with send(request, timeout=30) as response:
            obj = json.load(response)
        generation = obj["generation"]
        if obj["name"] != name or not generation.isascii() or not generation.isdecimal() or int(generation) == 0:
            raise ValueError("Invalid lock creation receipt")
        generation_file.write_text(generation)
    elif action == "release":
        generation = generation_file.read_text().strip()
        if not generation.isascii() or not generation.isdecimal() or int(generation) == 0:
            raise ValueError("Invalid lock generation")
        url = f"https://storage.googleapis.com/storage/v1/b/{bucket}/o/{quote(name, safe='')}?ifGenerationMatch={generation}"
        with send(Request(url, headers=headers, method="DELETE"), timeout=30):
            pass
    else:
        raise ValueError("Expected acquire, transfer or release")


if __name__ == "__main__":
    token = subprocess.check_output(["gcloud", "auth", "print-access-token"], text=True).strip()
    change_lock(*sys.argv[1:], Path(__file__).resolve().parents[2] / ".artifacts" / "release", token)
