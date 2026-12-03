"""Identify Git worktree inputs for local acceptance evidence."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess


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
        "scope": {
            "paths": "Git-tracked and non-ignored untracked working-tree paths",
            "symlinks": "link target only",
            "embedded_repositories": "checkout HEAD only",
        },
        "entries": entries,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path)
    args = parser.parse_args()
    root = Path(os.fsdecode(git(Path.cwd(), "rev-parse", "--show-toplevel").removesuffix(b"\n")))
    args.snapshot.write_text(json.dumps(capture(root), sort_keys=True) + "\n")


if __name__ == "__main__":
    main()
