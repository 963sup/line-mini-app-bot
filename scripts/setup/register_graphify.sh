#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
graphify_mcp="$root/.cache/codex-mcp/graphify/bin/graphify-mcp"
if [[ ! -x $graphify_mcp ]]; then
  echo 'graphify-mcp is required. Run scripts/setup/install_graphify.sh first.' >&2
  exit 1
fi
graphify_python=$(sed -n '1s/^#!//p' "$graphify_mcp")
if [[ ! -x $graphify_python ]]; then
  echo 'Graphify Python environment is invalid. Re-run scripts/setup/install_graphify.sh.' >&2
  exit 1
fi
printf -v launch 'cd %q && exec %q %q --graph %q' \
  "$root" "$graphify_python" "$root/scripts/tooling/graphify_mcp.py" \
  "$root/graphify-out/graph.json"
codex mcp add graphify -- bash -lc "$launch"
