"""Acquire or release one Cloud Storage object without listing its bucket."""
import json
import subprocess
import sys
from pathlib import Path
from urllib.parse import quote, urlencode
from urllib.request import Request, urlopen


def change_lock(action, bucket, name, workspace, token, send=urlopen):
    bucket = quote(bucket, safe="")
    generation_file = workspace / "lock-generation"
    headers = {"Authorization": "Bearer " + token}
    if action == "acquire":
        query = urlencode({"uploadType": "media", "name": name, "ifGenerationMatch": "0"})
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
        raise ValueError("Expected acquire or release")


if __name__ == "__main__":
    token = subprocess.check_output(["gcloud", "auth", "print-access-token"], text=True).strip()
    change_lock(*sys.argv[1:], Path(__file__).resolve().parents[2] / ".artifacts" / "release", token)
