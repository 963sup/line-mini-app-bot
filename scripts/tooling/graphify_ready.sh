#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
cd -- "$root"
graphify_bin="$root/.cache/codex-mcp/graphify/bin/graphify"
if [[ ! -x $graphify_bin ]]; then
  echo 'Graphify is required. Run scripts/setup/install_graphify.sh first.' >&2
  exit 1
fi

graphify() {
  "$graphify_bin" "$@"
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
