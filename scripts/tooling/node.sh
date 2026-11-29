#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
export npm_config_cache="$root/.cache/npm"
case "${1:-}" in
  pnpm)
    shift
    exec pnpm --store-dir="$(dirname "$root")/.pnpm-store" "$@"
    ;;
  npm|npx) exec "$@" ;;
  *) echo "Usage: $0 {npm|npx|pnpm} [args...]" >&2; exit 2 ;;
esac
