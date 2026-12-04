"""Publish a commit-scoped context catalog. Resolve current once per query session."""
import collections
import fcntl
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile

from worktree_snapshot import digest

ROOT = Path(__file__).resolve().parents[2]
BASE = ROOT / ".cache/context"
RUN = ROOT / "scripts/tooling/run"
ARTIFACTS = ("graph.json", "snapshot.json", "gopls-stats.json", "references.txt", "context.sqlite")



def reusable(directory, head, tree, versions):
    try:
        manifest = json.loads((directory / "manifest.json").read_text())
        return (manifest["worktreeHead"] == head and manifest["tree"] == tree
                and manifest["versions"] == versions and manifest["builder"] == digest(Path(__file__))
                and all(digest(directory / name) == manifest["digests"][name] for name in ARTIFACTS))
    except (OSError, ValueError, KeyError):
        return False


def verify_turbo_inheritance(source, tracked, nodes, edges):
    node_paths = {node[0]: node[2] for node in nodes}
    inheritance = {(node_paths[src], node_paths[dst]) for src, dst, relation in edges
                   if relation == "extends"}
    for name in tracked:
        config = Path(name)
        if config.name != "turbo.json":
            continue
        if "//" not in json.loads((source / config).read_text()).get("extends", []):
            continue
        workspace = next(parent for parent in config.parents
                         if (source / parent / "pnpm-workspace.yaml").is_file())
        target = (workspace / "turbo.json").as_posix()
        if (name, target) not in inheritance:
            raise ValueError(f"Missing Turbo workspace inheritance: {name} -> {target}")


def build(source, stage, head):
    def tool(*args, directory=source, output=None):
        subprocess.run([RUN, *args], cwd=directory, stdout=output, check=True)

    tool("repomix", "--style", "json", "--output", stage / "snapshot.json")
    # Graphify namespaces its content-addressed AST cache by extractor version.
    ast = BASE / "graphify-ast" / digest(ROOT / "scripts/tooling/graphify_update.py")
    ast.mkdir(parents=True, exist_ok=True)
    cache = source / "graphify-out/cache"
    cache.mkdir(parents=True, exist_ok=True)
    (cache / "ast").symlink_to(ast, target_is_directory=True)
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
    verify_turbo_inheritance(source, tracked, nodes, edges)
    paths = {n[2] for n in nodes} - {None}
    db = sqlite3.connect(stage / "context.sqlite")
    with db:
        db.executescript("""
            PRAGMA foreign_keys = ON;
            CREATE TABLE files(path text primary key, tracked int, graph int, snapshot text);
            CREATE TABLE nodes(id text primary key,label text,path text,location text,community int);
            CREATE TABLE edges(source text NOT NULL REFERENCES nodes(id),
                               target text NOT NULL REFERENCES nodes(id),relation text);
            CREATE TABLE go_references(symbol text,path text,location text);
        """)
        db.executemany("insert into files values(?,?,?,?)", (
            (p, p in tracked, p in paths, snapshot.get(p)) for p in tracked | paths))
        for table, rows, placeholders in (("nodes", nodes, "?,?,?,?,?"), ("edges", edges, "?,?,?"),
                                          ("go_references", refs, "?,?,?")):
            db.executemany(f"insert into {table} values({placeholders})", rows)
            if collections.Counter(rows) != collections.Counter(db.execute(f"select * from {table}")):
                raise ValueError(f"Catalog mismatch in {table}")
        db.execute("CREATE INDEX edges_source ON edges(source)")
        db.execute("CREATE INDEX edges_target ON edges(target)")
        if snapshot != dict(db.execute("select path,snapshot from files where snapshot is not null")):
            raise ValueError("Catalog snapshot mismatch")
    db.close()
    stats = json.loads((stage / "gopls-stats.json").read_text())
    manifest = dict(head=head, builder=digest(Path(__file__)), tracked=len(tracked), packed=len(snapshot),
                    packedGo=sum(p.endswith(".go") for p in snapshot), graphTracked=len(paths & tracked),
                    go=stats["WorkspaceStats"], digests={name: digest(stage / name) for name in ARTIFACTS})
    (stage / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")


def worktree(*, read_only=False):
    # A private Git index captures staged, unstaged and non-ignored new files
    # without changing the developer's index or creating a branch.
    with tempfile.TemporaryDirectory() as temp:
        env = {**os.environ, "GIT_INDEX_FILE": str(Path(temp) / "index")}
        if read_only:
            objects = subprocess.check_output(
                ["git", "rev-parse", "--path-format=absolute", "--git-path", "objects"],
                cwd=ROOT, text=True,
            ).strip()
            private_objects = Path(temp) / "objects"
            private_objects.mkdir()
            env["GIT_OBJECT_DIRECTORY"] = str(private_objects)
            env["GIT_ALTERNATE_OBJECT_DIRECTORIES"] = os.pathsep.join(
                value for value in (objects, env.get("GIT_ALTERNATE_OBJECT_DIRECTORIES")) if value
            )
        def git(*args):
            return subprocess.check_output(["git", *args], cwd=ROOT, env=env, text=True).strip()
        head = git("rev-parse", "HEAD")
        # Start with the real index so force-added files and staged removals
        # have the same membership as the user's checkout.
        index = Path(subprocess.check_output(["git", "rev-parse", "--path-format=absolute", "--git-path", "index"],
                                                 cwd=ROOT, text=True).strip())
        shutil.copyfile(index, env["GIT_INDEX_FILE"])
        git("add", "-A", "--", ".")
        return head, git("write-tree")


def graph_path():
    directory = (BASE / "current").resolve()
    graph = directory / "graph.json"
    try:
        manifest = json.loads((directory / "manifest.json").read_text())
        head, tree = worktree(read_only=True)
        if (manifest["worktreeHead"], manifest["tree"]) != (head, tree):
            raise ValueError("worktree has changed")
        if digest(graph) != manifest["digests"]["graph.json"]:
            raise ValueError("graph checksum mismatch")
    except (OSError, ValueError, KeyError, subprocess.CalledProcessError) as exc:
        raise SystemExit(f"Cannot use the shared Graphify index ({exc}). Run pnpm verify:index.") from exc
    print(graph)


def main():
    BASE.mkdir(parents=True, exist_ok=True)
    with (BASE / "refresh.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        head, tree = worktree()
        versions = {tool: subprocess.check_output([RUN, tool, flag], cwd=ROOT, text=True).strip()
                    for tool, flag in (("repomix", "--version"), ("graphify", "--version"), ("gopls", "version"))}
        current = BASE / "current"
        if reusable(current, head, tree, versions):
            print("Verified", current.resolve())
            return
        with tempfile.TemporaryDirectory() as temp:
            source = Path(temp) / "source"
            subprocess.run(["git", "clone", "--shared", "--no-checkout", "--quiet", ROOT, source], check=True)
            revision = head
            committed = subprocess.check_output(["git", "rev-parse", head + "^{tree}"], cwd=source, text=True).strip()
            if committed != tree:
                revision = subprocess.check_output(
                    ["git", "-c", "user.name=Verification", "-c", "user.email=verification@localhost",
                     "commit-tree", tree, "-p", head, "-m", "Index working tree"], cwd=source, text=True).strip()
            subprocess.run(["git", "checkout", "--quiet", "--detach", revision], cwd=source, check=True)
            stage = Path(tempfile.mkdtemp(prefix="generation-", dir=BASE))
            try:
                build(source, stage, revision)
                manifest_path = stage / "manifest.json"
                manifest = json.loads(manifest_path.read_text())
                manifest.update(worktreeHead=head, tree=tree, versions=versions)
                manifest_path.write_text(json.dumps(manifest, indent=2) + "\n")
                if not reusable(stage, head, tree, versions) or worktree() != (head, tree):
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
    if sys.argv[1:] == ["--graph-path"]:
        graph_path()
    elif len(sys.argv) == 1:
        main()
    else:
        raise SystemExit("Usage: context_catalog.py [--graph-path]")
