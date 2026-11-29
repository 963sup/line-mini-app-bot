#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
prefix="$root/.cache/codex-mcp/repomix"
readonly package='repomix@1.19.0'
if (( $# > 1 )) || [[ $# == 1 && $1 != --update && $1 != --register-only ]]; then
  echo "Usage: $0 [--update | --register-only]" >&2
  exit 2
fi
if [[ ${1:-} == --register-only ]]; then
  if [[ ! -x "$prefix/bin/repomix" ]]; then
    echo 'Repomix is required. Run scripts/setup/install_repomix.sh first.' >&2
    exit 1
  fi
elif [[ ${1:-} == --update || ! -x "$prefix/bin/repomix" ]]; then
  "$(dirname "$0")/../tooling/node.sh" npm install --global --prefix "$prefix" --no-audit --no-fund "$package"
fi
"$root/scripts/tooling/node.sh" node "$prefix/bin/repomix" --version
