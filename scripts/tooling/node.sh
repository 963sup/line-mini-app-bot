#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
source "$root/scripts/tooling/runtime-versions.sh"
node_bin="$root/.cache/codex-mcp/node-$node_version/bin"
case "${1:-}" in
  node|npm|npx) target=node; executable="$node_bin/$1" ;;
  pnpm)
    target=pnpm
    pnpm_package=$(sed -n 's/^[[:space:]]*"packageManager": "\(pnpm@[^"]*\)".*/\1/p' "$root/package.json")
    executable="$root/.cache/codex-mcp/$pnpm_package/bin/pnpm"
    export pnpm_config_store_dir="$root/.cache/pnpm-store"
    export pnpm_config_cache_dir="${pnpm_config_cache_dir:-$root/.cache/pnpm}"
    ;;
  *) echo "Usage: $0 {node|npm|npx|pnpm} [args...]" >&2; exit 2 ;;
esac
if [[ ! -x "$node_bin/node" || ! -x "$executable" ]]; then
  bash "$root/scripts/setup/install_runtimes.sh" "$target" >&2
fi
shift
export PATH="$node_bin:$PATH"
export npm_config_cache="$root/.cache/npm"
exec "$executable" "$@"
