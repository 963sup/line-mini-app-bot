#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
package=$(<"$root/scripts/tooling/graphify-package.txt")
codex mcp add graphify -- uv tool run --from "$package" graphify-mcp --graph "$root/graphify-out/graph.json"
