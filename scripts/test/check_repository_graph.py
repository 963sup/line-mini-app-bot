"""Regression checks for repository graph source adapters."""
import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
TEMP_ROOT = ROOT / ".cache" / "tmp"
TEMP_ROOT.mkdir(parents=True, exist_ok=True)
TOOLS = ROOT / "scripts/tooling"
spec = importlib.util.spec_from_file_location("repository_graph", TOOLS / "build_repository_graph.py")
graph = importlib.util.module_from_spec(spec)
spec.loader.exec_module(graph)


def write(root, name, content):
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content)


class RepositoryGraphTest(unittest.TestCase):
    def test_new_turbo_workspace_inherits_root(self):
        with tempfile.TemporaryDirectory(dir=TEMP_ROOT) as directory, patch.object(graph, "ROOT", Path(directory)):
            write(graph.ROOT, "turbo.json", '{"tasks":{"build":{},"check":{"dependsOn":["build"]}}}')
            write(graph.ROOT, "new/workspace/turbo.json", '{"extends":["//"],"tasks":{"check":{"dependsOn":["build","^check"]}}}')
            result = graph.Supplement([])
            result.turbo(["turbo.json", "new/workspace/turbo.json"])
            edges = {(edge["source"], edge["target"], edge["relation"]) for edge in result.edges}
            self.assertIn(("workspace:file:new/workspace/turbo.json", "workspace:file:turbo.json", "extends"), edges)
            self.assertIn(("workspace:turbo:new/workspace/turbo.json:check", "workspace:turbo:turbo.json:build", "depends_on"), edges)
            self.assertIn(("workspace:turbo:new/workspace/turbo.json:check", "workspace:turbo:new/workspace/turbo.json:^check", "depends_on"), edges)
            with self.assertRaisesRegex(ValueError, "missing root Turbo"):
                graph.Supplement([]).turbo(["new/workspace/turbo.json"])

    def test_new_go_declarations_and_qualified_reference(self):
        with tempfile.TemporaryDirectory(dir=TEMP_ROOT) as directory:
            root = Path(directory)
            write(root, "go.mod", "module example.test/graphfixture\n\ngo 1.24.0\n")
            write(root, "example/values.go", 'package example\nimport "errors"\nconst Version = 2\nvar ErrExample = errors.New("example")\n')
            write(root, "use.go", 'package fixture\nimport "example.test/graphfixture/example"\nfunc Value() int { return example.Version }\n')
            result = graph.run_json(
                [TOOLS / "go.sh", "run", TOOLS / "graph_go_symbols.go", root],
                cwd=root, files=["example/values.go", "use.go"],
            )
            self.assertIn({"name": "Version", "kind": "constant", "file": "example/values.go", "line": 3,
                           "id": "example.test/graphfixture/example.Version"}, result["symbols"])
            self.assertIn({"name": "ErrExample", "kind": "variable", "file": "example/values.go", "line": 4,
                           "id": "example.test/graphfixture/example.ErrExample"}, result["symbols"])
            self.assertIn({"file": "use.go", "line": 3, "id": "example.test/graphfixture/example.Version"},
                          result["references"])

    def test_new_route_and_postcss_configuration(self):
        with tempfile.TemporaryDirectory(dir=TEMP_ROOT) as directory:
            root = Path(directory)
            write(root, "pages/new.tsx", 'export { default } from "../features/new";\n')
            write(root, "features/new.tsx", "export default function Feature() { return null; }\n")
            write(root, "postcss.config.mjs", 'export default { plugins: { "sample-plugin": {} } };\n')
            records = graph.run_json(
                [TOOLS / "node.sh", "node", TOOLS / "graph_typescript_symbols.mts"],
                cwd=root, files=["pages/new.tsx", "postcss.config.mjs"],
            )
            self.assertIn({"file": "pages/new.tsx", "line": 1, "name": "{ default }",
                           "kind": "re-export", "target": "features/new.tsx"}, records)
            self.assertIn({"file": "postcss.config.mjs", "line": 1, "name": "sample-plugin",
                           "kind": "PostCSS plugin"}, records)

    def test_failed_extraction_aborts_before_writing_graph(self):
        with tempfile.TemporaryDirectory(dir=TEMP_ROOT) as directory:
            root = Path(directory)
            write(root, "broken.ts", "export const broken = 1;")
            with (
                patch.object(graph, "ROOT", root),
                patch.object(graph, "detect", return_value={"files": {"code": ["broken.ts"]}}),
                patch.object(graph, "extract", return_value={"failed_sources": ["broken.ts"]}),
                patch.object(graph.sys, "argv", ["builder", str(root / "out"), str(root / "cache")]),
            ):
                with self.assertRaisesRegex(SystemExit, "broken.ts"):
                    graph.main()
            self.assertFalse((root / "out").exists())


if __name__ == "__main__":
    unittest.main()
