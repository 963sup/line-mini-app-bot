#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
prefix="$root/.cache/codex-mcp/repomix"
source "$root/scripts/tooling/runtime-versions.sh"
readonly package="repomix@$repomix_version"
if (( $# > 1 )) || [[ $# == 1 && $1 != --update && $1 != --register-only ]]; then
  echo "Usage: $0 [--update | --register-only]" >&2
  exit 2
fi
source "$root/scripts/setup/ensure_node_tool.sh"
ensure_node_tool "$root" "$prefix" "$package" "${1:-}"
"$root/scripts/tooling/node.sh" node "$prefix/bin/repomix" --version
