"""Build and verify the repository graph before publishing it."""
import hashlib
import json
import subprocess
import sys
from collections import defaultdict
from pathlib import Path

from graphify.build import build
from graphify.detect import detect
from graphify.export import to_json
from graphify.extract import extract


ROOT = Path.cwd()
TOOLS = ROOT / "scripts/tooling"


def run_json(command, *, cwd=ROOT, files=None):
    output = subprocess.run(
        command, cwd=cwd, text=True, check=True, stdout=subprocess.PIPE,
        input=json.dumps(files) if files is not None else None,
    ).stdout
    return json.loads(output)


def relative(path):
    path = Path(path)
    return (path if path.is_absolute() else ROOT / path).resolve().relative_to(ROOT).as_posix()


def snapshot(paths):
    return {path: hashlib.sha256((ROOT / path).read_bytes()).hexdigest() for path in paths}


class Supplement:
    def __init__(self, nodes):
        self.nodes = {}
        self.edges = []
        self.files = {
            relative(node["source_file"]): node["id"]
            for node in nodes
            if node.get("source_file")
            and node.get("label") == Path(node["source_file"]).name
        }
        self.existing = {
            (relative(node["source_file"]), node["label"]): node["id"]
            for node in nodes if node.get("source_file")
        }
        self.structured_files = set()

    def file(self, path):
        if path not in self.files:
            self.files[path] = self.node("file:" + path, Path(path).name, path, 1, "file")
        return self.files[path]

    def node(self, key, name, path, line, kind):
        node_id = "workspace:" + key
        self.nodes[node_id] = {
            "id": node_id, "label": name, "file_type": "code",
            "source_file": path, "source_location": f"L{line}", "symbol_kind": kind,
            "_origin": "ast",
        }
        return node_id

    def edge(self, source, target, relation, path, line):
        if source != target:
            self.edges.append({
                "source": source, "target": target, "relation": relation,
                "source_file": path, "source_location": f"L{line}",
                "confidence": "EXTRACTED", "confidence_score": 1.0, "weight": 1.0,
                "_origin": "ast",
            })

    def declaration(self, key, name, path, line, kind):
        node_id = self.existing.get((path, name))
        if node_id is None:
            node_id = self.node(key, name, path, line, kind)
            self.edge(self.file(path), node_id, "contains", path, line)
        self.structured_files.add(path)
        return node_id

    def turbo(self, paths):
        configs = {path: json.loads((ROOT / path).read_text()) for path in paths}
        tasks = {}
        for path, config in configs.items():
            for name in config.get("tasks", {}):
                tasks[path, name] = self.declaration(
                    f"turbo:{path}:{name}", name, path, 1, "Turbo task",
                )
        root = "turbo.json"
        for path, config in configs.items():
            if "//" in config.get("extends", []):
                if root not in configs:
                    raise ValueError(f"{path} inherits a missing root Turbo configuration")
                self.edge(self.file(path), self.file(root), "extends", path, 1)
                self.structured_files.add(path)
            for name, spec in config.get("tasks", {}).items():
                for dependency in spec.get("dependsOn", []):
                    if dependency.startswith("$"):
                        continue
                    # Keep dependency scope explicit, including ^task and workspace#task.
                    if dependency.startswith("^") or "#" in dependency:
                        key = f"turbo:{path}:{dependency}"
                        target = self.node(key, dependency, path, 1, "Turbo task selector")
                    else:
                        target = tasks.get((path, dependency)) or tasks.get((root, dependency))
                        if target is None:
                            raise ValueError(f"{path} task {name} references missing task {dependency}")
                    self.edge(tasks[path, name], target, "depends_on", path, 1)

    def go(self, files):
        result = run_json(
            [TOOLS / "go.sh", "run", TOOLS / "graph_go_symbols.go", ROOT],
            cwd=ROOT / "backend", files=files,
        )
        ids = {
            record["id"]: self.declaration(
                "go:" + record["id"], record["name"], record["file"],
                record["line"], record["kind"],
            )
            for record in sorted(result["symbols"], key=lambda record: record["id"])
        }
        for record in sorted(result["references"], key=lambda r: (r["file"], r["line"], r["id"])):
            if record["id"] in ids:
                self.edge(self.file(record["file"]), ids[record["id"]], "references", record["file"], record["line"])
        for path in files:
            if Path(path).name != "go.mod":
                continue
            module = run_json([TOOLS / "go.sh", "mod", "edit", "-json"], cwd=(ROOT / path).parent)
            node = self.declaration(f"go-module:{path}", module["Module"]["Path"], path, 1, "Go module")
            for dependency in module.get("Require") or []:
                name = dependency["Path"]
                target = self.node(f"go-require:{path}:{name}", name, path, 1, "Go module requirement")
                self.edge(node, target, "requires", path, 1)

    def typescript(self, files):
        records = run_json(
            [TOOLS / "node.sh", "node", TOOLS / "graph_typescript_symbols.mts"], files=files,
        )
        eligible = set(files)
        for record in records:
            path, line, name, kind = (record[key] for key in ("file", "line", "name", "kind"))
            node = self.declaration(f"ts:{path}:{line}:{name}", name, path, line, kind)
            target = record.get("target")
            if target in eligible:
                self.edge(node, self.file(target), "re_exports", path, line)


def main():
    stage, cache = map(Path, sys.argv[1:])
    scan = detect(ROOT, cache_root=cache)["files"]
    code = sorted({relative(path) for path in scan["code"]})
    inputs = snapshot(code)
    turbo = [path for path in code if Path(path).name == "turbo.json"]
    other = [ROOT / path for path in code if path not in turbo]
    ast = extract(other, root=ROOT, cache_root=cache)
    if ast["failed_sources"]:
        raise SystemExit("Graphify extraction failed:\n" + "\n".join(ast["failed_sources"]))

    extra = Supplement(ast["nodes"])
    extra.turbo(turbo)
    extra.go(code)
    extra.typescript(code)
    graph = build([ast, {"nodes": list(extra.nodes.values()), "edges": extra.edges}], directed=True, root=ROOT)
    sources = defaultdict(list)
    for _, node in graph.nodes(data=True):
        if node.get("source_file"):
            sources[node["source_file"]].append(node)
    failed = [path for path in extra.structured_files if not any(
        node["label"] != Path(path).name for node in sources[path]
    )]
    skipped = {relative(path) for path in ast["skipped_sources"]}
    failed.extend(
        path for path in code
        if path not in skipped and not any(
            node["label"] != Path(path).name for node in sources[path]
        ) and (ROOT / path).read_text(errors="replace").strip()
    )
    final_scan = detect(ROOT, cache_root=cache)["files"]
    if {relative(path) for path in final_scan["code"]} != set(code) or snapshot(code) != inputs:
        raise SystemExit("Graph sources changed during extraction; rerun the rebuild")
    if failed:
        raise SystemExit("Missing graph coverage:\n" + "\n".join(sorted(set(failed))))
    coverage = {}
    for path in code:
        coverage[path] = (
            "structured" if any(node["label"] != Path(path).name for node in sources[path])
            else "skipped by extractor" if not sources[path] and path in skipped
            else "file only"
        )
    for kind, paths in scan.items():
        if kind != "code":
            for path in paths:
                coverage.setdefault(relative(path), f"outside code graph ({kind})")
    tracked = subprocess.check_output(
        ["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"],
        cwd=ROOT,
    ).decode().split("\0")
    for path in sorted(set(tracked)):
        if (ROOT / path).is_file():
            coverage.setdefault(path, "outside Graphify scan scope")
    out = stage / "graphify-out"
    out.mkdir()
    if not to_json(graph, {}, str(out / "graph.json")):
        raise SystemExit("Graphify declined to write the verified graph")
    (out / "coverage.json").write_text(json.dumps(coverage, ensure_ascii=False, indent=2) + "\n")
    (out / "source_hashes.json").write_text(json.dumps(inputs, sort_keys=True) + "\n")
    file_only = [path for path, status in coverage.items() if status == "file only"]
    print(f"Verified coverage for {len(code)} code inputs; {len(file_only)} file-only inputs.")
    for path in file_only:
        print(f"File-only graph coverage: {path}")


if __name__ == "__main__":
    main()
