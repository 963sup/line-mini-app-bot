#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
prefix="$root/.cache/codex-mcp/next-devtools-mcp"
readonly package='next-devtools-mcp@0.4.2'
if (( $# > 1 )) || [[ $# == 1 && $1 != --update && $1 != --register-only && $1 != --install-only ]]; then
  echo "Usage: $0 [--update | --register-only | --install-only]" >&2
  exit 2
fi
source "$root/scripts/setup/ensure_node_tool.sh"
ensure_node_tool "$root" "$prefix" "$package" "${1:-}"
[[ ${1:-} != --install-only ]] || exit 0
printf -v launch 'cd %q && exec %q node %q' "$root/frontend/miniapp" "$root/scripts/tooling/node.sh" "$prefix/bin/next-devtools-mcp"
codex mcp add next-devtools \
  --env "NPM_CONFIG_CACHE=$root/.cache/npm" \
  -- bash -lc "$launch"
