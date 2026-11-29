#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
package=$(<"$root/scripts/tooling/graphify-package.txt")
mkdir -p "$root/.cache/uv" "$root/.cache/uv-tools"
printf -v launch 'cd %q && exec uv tool run --from %q graphify-mcp --graph %q' \
  "$root" "$package" "$root/graphify-out/graph.json"
codex mcp add graphify \
  --env "UV_CACHE_DIR=$root/.cache/uv" \
  --env "UV_TOOL_DIR=$root/.cache/uv-tools" \
  -- bash -lc "$launch"
