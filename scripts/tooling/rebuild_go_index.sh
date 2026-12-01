#!/usr/bin/env bash
set -euo pipefail

mode=${1:-all}
case "$mode" in
  graph|bundle|packages|all) ;;
  *) echo 'Usage: rebuild_go_index.sh [graph|bundle|packages|all]' >&2; exit 2 ;;
esac

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
output=$(mktemp -d)
printf 'Go analysis directory: %s\n' "$output"

if [[ $mode != packages ]]; then
  mkdir "$output/source"
  git ls-files -z --cached --others --exclude-standard -- '*.go' |
    while IFS= read -r -d '' path; do
      if [[ -f $path ]]; then printf '%s\0' "$path"; fi
    done > "$output/files.nul"
  test -s "$output/files.nul"
  tar --null -T "$output/files.nul" -cf - | tar -C "$output/source" -xf -
fi

if [[ $mode == graph || $mode == all ]]; then
  "$root/.cache/codex-mcp/graphify/bin/graphify" extract "$output/source" --code-only --no-cluster
  test -s "$output/source/graphify-out/graph.json"
fi

if [[ $mode == bundle || $mode == all ]]; then
  "$root/scripts/tooling/node.sh" node "$root/.cache/codex-mcp/repomix/bin/repomix" \
    "$output/source" --include '**/*.go' --output "$output/go.xml"
  test -s "$output/go.xml"
fi

if [[ $mode == packages || $mode == all ]]; then
  cd "$root/backend"
  "$root/scripts/tooling/go.sh" list -deps -test -json ./... > "$output/packages.jsonstream"
fi
printf 'Completed %s rebuild in %s\n' "$mode" "$output"
