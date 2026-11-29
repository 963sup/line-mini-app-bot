#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
export npm_config_cache="$root/.cache/npm"
case "${1:-}" in
  pnpm)
    shift
    export pnpm_config_store_dir="$(dirname "$root")/.pnpm-store"
    exec pnpm "$@"
    ;;
  npm|npx) exec "$@" ;;
  *) echo "Usage: $0 {npm|npx|pnpm} [args...]" >&2; exit 2 ;;
esac
