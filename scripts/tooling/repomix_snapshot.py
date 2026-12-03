"""Identify Git worktree inputs and verify the text selected by Repomix."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess
from xml.etree import ElementTree


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def git(root, *args):
    return subprocess.check_output(["git", "-C", root, *args])


def head(root):
    result = subprocess.run(
        ["git", "-C", root, "rev-parse", "--verify", "--quiet", "HEAD"],
        capture_output=True, check=False,
    )
    if result.returncode == 1:  # A repository before its first commit.
        return None
    result.check_returncode()
    return result.stdout.decode("ascii").strip()


def capture(root):
    revision = head(root)
    paths = git(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
    entries = {}
    for name in sorted(set(os.fsdecode(paths).split("\0")) - {""}):
        relative = Path(name)
        path = root / relative
        # Git's index can still list descendants of a directory replaced by a
        # worktree symlink. Those descendants are no longer repository files.
        if any((root / parent).is_symlink() for parent in relative.parents):
            continue
        try:
            mode = path.lstat().st_mode
        except (FileNotFoundError, NotADirectoryError):
            continue
        if stat.S_ISLNK(mode):
            entries[name] = {"kind": "symlink", "target": os.readlink(path)}
        elif stat.S_ISREG(mode):
            entries[name] = {"kind": "file", "executable": mode & 0o111, "sha256": digest(path)}
        elif stat.S_ISDIR(mode):
            # Git reports an embedded repository as a single entry. Its own
            # source tree belongs to a separate worktree and scope.
            entries[name] = {"kind": "directory", "head": head(path) if (path / ".git").exists() else None}
        else:
            entries[name] = {"kind": "special", "mode": stat.S_IFMT(mode)}
    if revision != head(root):
        raise SystemExit("Git HEAD changed during source capture")
    return {
        "head": revision,
        # verify.sh also consumes release tags. Fetching a tag can change the
        # compatibility checks without changing HEAD or any working-tree file.
        "tag_refs": git(root, "for-each-ref", "--sort=refname",
                        "--format=%(objectname) %(refname)", "refs/tags").decode().splitlines(),
        "scope": {
            "paths": "Git-tracked and non-ignored untracked working-tree paths",
            "symlinks": "link target only",
            "embedded_repositories": "checkout HEAD only",
        },
        "entries": entries,
    }


def verify_bundle(before, root, bundle):
    selected = {}
    for _, element in ElementTree.iterparse(bundle, events=("end",)):
        if element.tag == "file":
            name = element.attrib["path"]
            entry = before["entries"].get(name)
            if not entry or entry["kind"] != "file" or name in selected:
                raise SystemExit(f"Bundled source is duplicated or outside the snapshot: {name}")
            path = root / name
            if path.is_symlink() or any((root / parent).is_symlink() for parent in Path(name).parents):
                raise SystemExit(f"Bundled source is now a symlink: {name}")
            data = path.read_bytes()
            if hashlib.sha256(data).hexdigest() != entry["sha256"]:
                raise SystemExit(f"Bundled source changed: {name}")
            source = data.decode("utf-8-sig").replace("\r\n", "\n").replace("\r", "\n").strip()
            if (element.text or "") != source:
                raise SystemExit(f"Bundled content differs from the working tree: {name}")
            selected[name] = entry["sha256"]
        element.clear()
    if not selected:
        raise SystemExit("Bundle contains no source files")
    bundle_hash = digest(bundle)
    if capture(root) != before:
        raise SystemExit("Repository inputs changed during bundle capture")
    return {"bundle_sha256": bundle_hash, "sources": selected}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    parser.add_argument("--bundle", type=Path)
    args = parser.parse_args()
    root = Path(os.fsdecode(git(Path.cwd(), "rev-parse", "--show-toplevel").removesuffix(b"\n")))
    if args.bundle is None:
        manifest = capture(root)
    else:
        manifest = verify_bundle(json.loads(args.snapshot.read_text()), root, args.bundle)
    args.snapshot.write_text(json.dumps(manifest, sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
