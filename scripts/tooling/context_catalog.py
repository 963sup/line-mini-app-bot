"""Publish a commit-scoped context catalog. Resolve current once per query session."""
import collections
import fcntl
import hashlib
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
BASE = ROOT / ".cache/context"
RUN = ROOT / "scripts/tooling/run"
ARTIFACTS = ("graph.json", "snapshot.json", "gopls-stats.json", "references.txt", "context.sqlite")


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def reusable(directory, head):
    try:
        manifest = json.loads((directory / "manifest.json").read_text())
        return (manifest["head"] == head and manifest["builder"] == digest(Path(__file__))
                and all(digest(directory / name) == manifest["digests"][name] for name in ARTIFACTS))
    except (OSError, ValueError, KeyError):
        return False


def build(source, stage, head):
    def tool(*args, directory=source, output=None):
        subprocess.run([RUN, *args], cwd=directory, stdout=output, check=True)

    tool("repomix", "--style", "json", "--output", stage / "snapshot.json")
    tool("graphify", "update", ".")
    shutil.copyfile(source / "graphify-out/graph.json", stage / "graph.json")
    backend = source / "backend"
    with (stage / "gopls-stats.json").open("w") as out:
        tool("gopls", "stats", directory=backend, output=out)
    webhook = Path("internal/transport/line/webhook.go")
    lines = (backend / webhook).read_text().splitlines()
    line = next(i for i, text in enumerate(lines, 1) if text.startswith("func RegisterWebhook("))
    result = subprocess.check_output([RUN, "gopls", "references", f"{webhook}:{line}:6"], cwd=backend, text=True)
    refs = []
    for row in result.splitlines():
        path, position = row.split(":", 1)
        refs.append(("RegisterWebhook", str(Path(path).relative_to(source)), position))
    (stage / "references.txt").write_text("".join(f"{path}:{pos}\n" for _, path, pos in refs))
    graph = json.loads((stage / "graph.json").read_text())
    snapshot = json.loads((stage / "snapshot.json").read_text())["files"]
    tracked = set(subprocess.check_output(["git", "ls-files", "-z"], cwd=source).decode().split("\0")[:-1])
    if graph["built_at_commit"] != head or any(
        path not in tracked or (source / path).read_text().strip() != value.strip()
        for path, value in snapshot.items()
    ):
        raise ValueError("Captured inputs differ from the selected commit")
    subprocess.run(["git", "diff", "--exit-code", "HEAD"], cwd=source, check=True)
    nodes = [tuple(n.get(k) for k in ("id", "label", "source_file", "source_location", "community"))
             for n in graph["nodes"]]
    edges = [(e["source"], e["target"], e.get("relation")) for e in graph["links"]]
    paths = {n[2] for n in nodes} - {None}
    db = sqlite3.connect(stage / "context.sqlite")
    with db:
        db.executescript("""
            CREATE TABLE files(path text primary key, tracked int, graph int, snapshot text);
            CREATE TABLE nodes(id text primary key,label text,path text,location text,community int);
            CREATE TABLE edges(source text,target text,relation text);
            CREATE TABLE go_references(symbol text,path text,location text);
        """)
        db.executemany("insert into files values(?,?,?,?)", (
            (p, p in tracked, p in paths, snapshot.get(p)) for p in tracked | paths))
        for table, rows, placeholders in (("nodes", nodes, "?,?,?,?,?"), ("edges", edges, "?,?,?"),
                                          ("go_references", refs, "?,?,?")):
            db.executemany(f"insert into {table} values({placeholders})", rows)
            if collections.Counter(rows) != collections.Counter(db.execute(f"select * from {table}")):
                raise ValueError(f"Catalog mismatch in {table}")
        if snapshot != dict(db.execute("select path,snapshot from files where snapshot is not null")):
            raise ValueError("Catalog snapshot mismatch")
    db.close()
    stats = json.loads((stage / "gopls-stats.json").read_text())
    manifest = dict(head=head, builder=digest(Path(__file__)), tracked=len(tracked), packed=len(snapshot),
                    packedGo=sum(p.endswith(".go") for p in snapshot), graphTracked=len(paths & tracked),
                    go=stats["WorkspaceStats"], digests={name: digest(stage / name) for name in ARTIFACTS})
    (stage / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")


def main():
    BASE.mkdir(parents=True, exist_ok=True)
    with (BASE / "refresh.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        head = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
        current = BASE / "current"
        if reusable(current, head):
            print("Verified", current.resolve())
            return
        with tempfile.TemporaryDirectory() as temp:
            source = Path(temp) / "source"
            subprocess.run(["git", "clone", "--shared", "--no-checkout", "--quiet", ROOT, source], check=True)
            subprocess.run(["git", "checkout", "--quiet", "--detach", head], cwd=source, check=True)
            stage = Path(tempfile.mkdtemp(prefix="generation-", dir=BASE))
            try:
                build(source, stage, head)
                if not reusable(stage, head):
                    raise ValueError("Generation verification failed")
                pointer = BASE / ".current-next"
                pointer.unlink(missing_ok=True)
                pointer.symlink_to(stage.name)
                os.replace(pointer, current)
            except BaseException:
                shutil.rmtree(stage)
                raise
        print("Published", current.resolve())


if __name__ == "__main__":
    main()
