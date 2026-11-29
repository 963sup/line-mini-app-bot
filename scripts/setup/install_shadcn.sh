#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
prefix="$root/.cache/codex-mcp/shadcn"
readonly package='shadcn@4.23.1'
if (( $# > 1 )) || [[ $# == 1 && $1 != --update && $1 != --register-only ]]; then
  echo "Usage: $0 [--update | --register-only]" >&2
  exit 2
fi
if [[ ${1:-} == --register-only ]]; then
  if [[ ! -x "$prefix/bin/shadcn" ]]; then
    echo 'shadcn is required. Run scripts/setup/install_shadcn.sh first.' >&2
    exit 1
  fi
elif [[ ${1:-} == --update || ! -x "$prefix/bin/shadcn" ]]; then
  "$(dirname "$0")/../tooling/node.sh" npm install --global --prefix "$prefix" --no-audit --no-fund "$package"
fi
printf -v launch 'cd %q && exec %q mcp' "$root/frontend/miniapp" "$prefix/bin/shadcn"
codex mcp add shadcn \
  --env "NPM_CONFIG_CACHE=$root/.cache/npm" \
  -- bash -lc "$launch"
