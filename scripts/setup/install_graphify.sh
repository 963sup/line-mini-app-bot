#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
source "$root/scripts/tooling/runtime-versions.sh"
cache="$root/.cache/codex-mcp"
export UV_CACHE_DIR="$root/.cache/uv"
export UV_PYTHON_INSTALL_DIR="$cache/python"
export UV_TOOL_DIR="$cache/graphify/tools"
export UV_TOOL_BIN_DIR="$cache/graphify/bin"
args=()
case "${1:-}" in
  '') ;;
  --update) args+=(--upgrade) ;;
  *) echo "Usage: $0 [--update]" >&2; exit 2 ;;
esac
(( $# <= 1 )) || exit 2
"$cache/uv-$uv_version/uv" tool install --managed-python --python "$graphify_python_version" \
  "${args[@]}" "graphifyy[mcp]==$graphify_version"
"$UV_TOOL_BIN_DIR/graphify" --version
