#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
mkdir -p .artifacts
output="$root/.artifacts/repomix-full.xml"
temporary="$root/.artifacts/repomix-full.tmp.xml"
trap 'rm -f -- "$temporary"' EXIT
source_sha=$(git rev-parse HEAD)
repomix="$root/.cache/codex-mcp/repomix/bin/repomix"
if [[ ! -x $repomix ]]; then
  echo 'Repomix is required. Run scripts/setup/install_repomix.sh first.' >&2
  exit 1
fi

"$root/scripts/tooling/node.sh" node "$repomix" --style xml --output "$temporary"
if [[ $(git rev-parse HEAD) != "$source_sha" ]]; then
  echo 'HEAD changed while Repomix was running; rerun for a consistent bundle.' >&2
  exit 1
fi
mv -f -- "$temporary" "$output"
printf '%s\n' "$source_sha" > "$root/.artifacts/repomix-full.sha"
printf 'Repomix bundle: %s\n' "$output"
