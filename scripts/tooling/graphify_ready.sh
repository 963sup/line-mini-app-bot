#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
cd -- "$root"
export UV_CACHE_DIR="$root/.cache/uv"
export UV_TOOL_DIR="$root/.cache/uv-tools"
mkdir -p "$UV_CACHE_DIR" "$UV_TOOL_DIR"

graphify() {
  uv tool run --from "$(<scripts/tooling/graphify-package.txt)" graphify "$@"
}

if [[ -s graphify-out/graph.json ]]; then
  graphify update .
else
  graphify extract . --code-only
fi

if [[ ! -s graphify-out/graph.json ]]; then
  echo 'Graphify did not produce graphify-out/graph.json.' >&2
  exit 1
fi

graphify cluster-only .
