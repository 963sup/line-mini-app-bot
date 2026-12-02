"""Capture repository input identities and verify files selected by Repomix."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
from xml.etree import ElementTree

def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()

def candidates():
    names = subprocess.check_output(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"]
    ).decode().split("\0")
    return {name for name in names if name and not Path(name).is_symlink() and Path(name).is_file()}

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("snapshot", type=Path)
parser.add_argument("--bundle", type=Path)
args = parser.parse_args()
names = candidates()
if args.bundle is None:
    hashes = {name: digest(Path(name)) for name in sorted(names)}
    args.snapshot.write_text(json.dumps(hashes))
else:
    hashes = json.loads(args.snapshot.read_text())
    if names != hashes.keys():
        raise SystemExit("Repository input paths changed during capture")
    selected = {}
    for _, element in ElementTree.iterparse(args.bundle, events=("end",)):
        if element.tag == "file":
            name = element.attrib["path"]
            if name not in hashes or name in selected or digest(Path(name)) != hashes[name]:
                raise SystemExit(f"Bundled source changed or is outside the snapshot: {name}")
            source = Path(name).read_text(encoding="utf-8-sig").strip()
            if (element.text or "") != source:
                raise SystemExit(f"Bundled content differs from the working tree: {name}")
            selected[name] = hashes[name]
        element.clear()
    if not selected:
        raise SystemExit("Bundle contains no source files")
    args.snapshot.write_text(json.dumps({"bundle_sha256": digest(args.bundle), "sources": selected}, sort_keys=True) + "\n")
