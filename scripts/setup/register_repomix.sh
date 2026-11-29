#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
mkdir -p "$root/.cache/npm"
printf -v launch 'cd %q && exec npx --yes repomix@1.19.0 --mcp' "$root"
codex mcp add repomix \
  --env "NPM_CONFIG_CACHE=$root/.cache/npm" \
  -- bash -lc "$launch"
