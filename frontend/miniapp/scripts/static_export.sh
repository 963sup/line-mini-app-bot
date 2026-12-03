#!/usr/bin/env bash
# Build the static export and pin a complete generation for browser tests.
set -euo pipefail

project=$(cd "$(dirname "$0")/.." && pwd)
state="$project/.cache/static-export"
mkdir -p "$state"
exec 9>>"$state/lock"

snapshot() {
  local destination=$1 pending
  if [[ -e "$state/incomplete" || ! -f "$project/out/index.html" || ! -d "$project/out/_next/static" ]]; then
    echo "A successful MINI App build is required for a browser snapshot." >&2
    return 1
  fi
  if [[ -e "$destination" || -L "$destination" ]]; then
    echo "Browser snapshot already exists: $destination" >&2
    return 1
  fi
  pending=$(mktemp -d -- "${destination}.XXXXXXXX")
  if ! cp -R -- "$project/out/." "$pending" || ! mv -T -- "$pending" "$destination"; then
    rm -rf -- "$pending"
    return 1
  fi
}

case "${1:-}" in
  build)
    shift
    flock -x 9
    cd "$project"
    touch "$state/incomplete"
    pnpm prepare-assets
    next build "$@"
    rm -f "$state/incomplete"
    if [[ -n ${MINIAPP_BUILD_SNAPSHOT:-} ]]; then snapshot "$MINIAPP_BUILD_SNAPSHOT"; fi
    ;;
  snapshot)
    [[ $# -eq 2 ]] || { echo 'Usage: static_export.sh snapshot DESTINATION' >&2; exit 2; }
    flock -s 9
    snapshot "$2"
    ;;
  *) echo 'Usage: static_export.sh {build [Next.js options]|snapshot DESTINATION}' >&2; exit 2 ;;
esac
