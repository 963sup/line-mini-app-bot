#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
export UV_CACHE_DIR="$root/.cache/uv"
export UV_TOOL_DIR="$root/.cache/uv-tools"
export UV_TOOL_BIN_DIR="$root/.cache/codex-mcp/graphify/bin"
export PATH="$UV_TOOL_BIN_DIR:$PATH"
mkdir -p "$UV_CACHE_DIR" "$UV_TOOL_DIR" "$UV_TOOL_BIN_DIR"
if (( $# > 1 )) || [[ $# == 1 && $1 != --update ]]; then
	echo "Usage: $0 [--update]" >&2
	exit 2
fi
"$(dirname -- "${BASH_SOURCE[0]}")/install_graphify_anyio.sh" "${@}"

graphify --version
