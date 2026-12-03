"""Generate or verify the documented direct imports between Go business modules."""

import argparse
from collections import defaultdict
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[2]
DOCUMENT = ROOT / "docs/architecture/boundaries.md"
HEADING = "## 業務套件的實際匯入"
FENCE = "```mermaid\n"


def render_graph():
    output = subprocess.check_output(
        [
            ROOT / "scripts/tooling/go.sh",
            "-C", "backend", "list",
            "-f", "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}",
            "./internal/business/...",
        ],
        cwd=ROOT,
        text=True,
    )
    prefix = "github.com/963sup/line-mini-app-bot/internal/business/"
    shared_packages = {
        "internal/adapter/governancehttp": ("sharedHTTP", "business/internal HTTP 回應"),
        "internal/resourceid": ("sharedResourceID", "business/internal 儲存庫資源 ID 格式"),
        "internal/number": ("sharedNumber", "business/internal 瀏覽器安全整數"),
    }
    edges = defaultdict(set)
    for line in output.splitlines():
        package, *imports = line.split()
        owner = package.removeprefix(prefix).split("/")[0]
        for dependency in imports:
            if dependency.startswith(prefix):
                target = dependency.removeprefix(prefix)
                module = target.split("/")[0]
                if module == "internal":
                    module, _ = shared_packages[target]
                edges[owner].add(module)
        edges[owner].discard(owner)

    rows = ["flowchart LR"]
    for owner, dependencies in sorted(edges.items()):
        if owner == "internal":
            continue
        rows.append(f"  {owner}" + (" --> " + " & ".join(sorted(dependencies)) if dependencies else ""))
    for node, label in shared_packages.values():
        if any(node in targets for targets in edges.values()):
            rows.append(f'  {node}["{label}"]')
    return "\n".join(rows) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--write", action="store_true")
    args = parser.parse_args()
    document = DOCUMENT.read_text(encoding="utf-8")
    start = document.index(FENCE, document.index(HEADING)) + len(FENCE)
    end = document.index("```", start)
    expected = render_graph()
    if document[start:end] == expected:
        return
    if not args.write:
        parser.exit(1, "Business import graph is stale. Run python3 scripts/check/business_import_graph.py --write.\n")
    DOCUMENT.write_text(document[:start] + expected + document[end:], encoding="utf-8")


if __name__ == "__main__":
    main()
