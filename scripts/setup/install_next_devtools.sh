#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
prefix="$root/.cache/codex-mcp/next-devtools-mcp"
readonly package='next-devtools-mcp@0.4.2'
if (( $# > 1 )) || [[ $# == 1 && $1 != --update && $1 != --register-only && $1 != --install-only ]]; then
  echo "Usage: $0 [--update | --register-only | --install-only]" >&2
  exit 2
fi
if [[ ${1:-} == --register-only ]]; then
  if [[ ! -x "$prefix/bin/next-devtools-mcp" ]]; then
    echo 'next-devtools-mcp is required. Run scripts/setup/install_next_devtools.sh first.' >&2
    exit 1
  fi
elif [[ ${1:-} == --update || ! -x "$prefix/bin/next-devtools-mcp" ]]; then
  "$(dirname "$0")/../tooling/node.sh" npm install --global --prefix "$prefix" --no-audit --no-fund "$package"
fi
[[ ${1:-} != --install-only ]] || exit 0
printf -v launch 'cd %q && exec %q node %q' "$root/frontend/miniapp" "$root/scripts/tooling/node.sh" "$prefix/bin/next-devtools-mcp"
codex mcp add next-devtools \
  --env "NPM_CONFIG_CACHE=$root/.cache/npm" \
  -- bash -lc "$launch"
