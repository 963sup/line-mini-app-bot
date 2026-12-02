#!/usr/bin/env bash
set -euo pipefail

mode=${1:-all}
case "$mode" in
  graph|bundle|packages|all) ;;
  *) echo 'Usage: rebuild_go_index.sh [graph|bundle|packages|all]' >&2; exit 2 ;;
esac

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
temp_root="${GO_INDEX_OUTPUT_PARENT:-$root/.cache/tmp}"
mkdir -p "$temp_root"
output=$(mktemp -d "$temp_root/go-index.XXXXXXXX")
printf 'Go analysis directory: %s\n' "$output"

source_files() {
  git ls-files -z --cached --others --exclude-standard -- '*.go' |
    LC_ALL=C sort -zu |
    while IFS= read -r -d '' path; do
      if [[ -f $path && ! -L $path ]]; then printf '%s\0' "$path"; fi
    done
}

git rev-parse HEAD > "$output/head"
if [[ $mode != packages ]]; then
  mkdir "$output/source"
  source_files > "$output/files.nul"
  test -s "$output/files.nul"
  xargs -0 sha256sum --zero -- < "$output/files.nul" > "$output/source.sha256"
  tar --null -T "$output/files.nul" -cf - | tar -C "$output/source" -xf -
  if ! (cd "$output/source" &&
    xargs -0 sha256sum --zero -- < "$output/files.nul" | cmp -s "$output/source.sha256" -); then
    echo 'Go snapshot changed while copying; rerun the rebuild.' >&2
    exit 1
  fi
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
  (cd "$root/backend" && "$root/scripts/tooling/go.sh" list -deps -test -json ./...) > "$output/packages.jsonstream"
fi
if [[ $(git rev-parse HEAD) != "$(<"$output/head")" ]] ||
  { [[ $mode != packages ]] &&
    { ! source_files | cmp -s "$output/files.nul" - ||
      ! xargs -0 sha256sum --zero -- < "$output/files.nul" | cmp -s "$output/source.sha256" -; }; }; then
  echo 'Go index inputs changed during the rebuild; rerun before use.' >&2
  exit 1
fi
printf 'Completed %s rebuild in %s\n' "$mode" "$output"
