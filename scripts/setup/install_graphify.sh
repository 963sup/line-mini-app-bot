#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
source "$root/scripts/tooling/runtime-versions.sh"
uv="$root/.cache/codex-mcp/uv-$uv_version/uv"
if [[ ! -x "$uv" ]]; then
  echo 'Run bash scripts/setup/install_runtimes.sh first.' >&2
  exit 1
fi
package=$(<"$root/scripts/tooling/graphify-package.txt")
readonly mcp_package='mcp==1.25.0'
readonly anyio_package='anyio==4.14.2'
readonly boto3_package='boto3==1.44.16'
export UV_CACHE_DIR="$root/.cache/uv"
export UV_PYTHON_INSTALL_DIR="$root/.cache/codex-mcp/python"
export UV_PYTHON_PREFERENCE=only-managed
export UV_TOOL_DIR="$root/.cache/codex-mcp/graphify/tools"
export UV_TOOL_BIN_DIR="$root/.cache/codex-mcp/graphify/bin"
export PATH="$UV_TOOL_BIN_DIR:$PATH"
mkdir -p "$UV_CACHE_DIR" "$UV_TOOL_DIR" "$UV_TOOL_BIN_DIR"
if (( $# > 1 )) || [[ $# == 1 && $1 != --update ]]; then
	echo "Usage: $0 [--update]" >&2
	exit 2
fi
graphify_python=
if [[ -x "$UV_TOOL_BIN_DIR/graphify-mcp" ]]; then
  graphify_python=$(sed -n '1s/^#!//p' "$UV_TOOL_BIN_DIR/graphify-mcp")
fi
verify_environment() {
  [[ -x $graphify_python ]] && "$graphify_python" -c '
import importlib.metadata as metadata
from pathlib import Path
import platform
import sys

assert platform.python_version() == sys.argv[1]
assert Path(sys.base_prefix).resolve().is_relative_to(Path(sys.argv[2]).resolve())
for requirement in sys.argv[3:]:
    name, version = requirement.split("==", 1)
    assert metadata.version(name.split("[", 1)[0]) == version
' "$graphify_python_version" "$UV_PYTHON_INSTALL_DIR" "$package" "$anyio_package" "$mcp_package" "$boto3_package"
}
if [[ ${1:-} == --update ]] || ! verify_environment >/dev/null 2>&1; then
  "$uv" tool install --python "$graphify_python_version" --force --link-mode=copy \
    --with "$anyio_package" --with "$mcp_package" --with "$boto3_package" "$package"
  graphify_python=$(sed -n '1s/^#!//p' "$UV_TOOL_BIN_DIR/graphify-mcp")
fi

"$UV_TOOL_BIN_DIR/graphify" --version
verify_environment
