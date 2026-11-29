#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
source "$root/scripts/tooling/runtime-versions.sh"
node_bin="$root/.cache/codex-mcp/node-$node_version/bin"
if [[ ! -x "$node_bin/node" ]]; then
  echo 'Run bash scripts/setup/install_runtimes.sh first.' >&2
  exit 1
fi
export PATH="$node_bin:$PATH"
export npm_config_cache="$root/.cache/npm"
case "${1:-}" in
  pnpm)
    shift
    export pnpm_config_store_dir="$root/.cache/pnpm-store"
    pnpm_package=$(sed -n 's/^[[:space:]]*"packageManager": "\(pnpm@[^"]*\)".*/\1/p' "$root/package.json")
    exec "$root/.cache/codex-mcp/$pnpm_package/bin/pnpm" "$@"
    ;;
  node|npm|npx) exec "$node_bin/$@" ;;
  *) echo "Usage: $0 {node|npm|npx|pnpm} [args...]" >&2; exit 2 ;;
esac
