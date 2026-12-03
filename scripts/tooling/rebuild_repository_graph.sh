#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
cd -- "$root"
graphify_bin="$root/.cache/codex-mcp/graphify/bin/graphify"
if [[ ! -x $graphify_bin ]]; then
  echo 'Graphify is required. Run scripts/setup/install_graphify.sh first.' >&2
  exit 1
fi

if (( $# > 1 )) || [[ $# == 1 && $1 != --force ]]; then
  echo "Usage: $0 [--force]" >&2
  exit 2
fi

graphify_python=$(sed -n '1s/^#!//p' "$graphify_bin")
out="$root/graphify-out"
mkdir -p "$out"
exec 9>"$out/.rebuild.lock"
flock -n 9 || { echo 'Another graph rebuild is running.' >&2; exit 1; }
stage=$(mktemp -d "$out/.rebuild.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cache="$root/.cache/repository-graph"
if [[ ${1:-} == --force ]]; then
  cache="$stage/cache"
fi
mkdir -p "$cache"
"$graphify_python" "$root/scripts/tooling/build_repository_graph.py" "$stage" "$cache"
"$root/scripts/tooling/run" graphify cluster-only "$stage" --no-label
(
  cd "$stage/graphify-out"
  sha256sum graph.json source_hashes.json > graph.sha256
)
for artifact in graph.json graph.html GRAPH_REPORT.md coverage.json source_hashes.json; do
  test -s "$stage/graphify-out/$artifact"
done
for artifact in graph.html GRAPH_REPORT.md coverage.json source_hashes.json graph.json graph.sha256; do
  mv -f -- "$stage/graphify-out/$artifact" "$out/$artifact"
done
