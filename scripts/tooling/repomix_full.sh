#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
mkdir -p .artifacts
# Serialize writers so the same staging paths can be reused after an interruption.
exec 9>.artifacts/repomix-full.lock
flock -n 9 || { echo 'Another Repomix build is running.' >&2; exit 1; }
output="$root/.artifacts/repomix-full.xml"
temporary="$root/.artifacts/repomix-full.tmp.xml"
checksum="$output.sha256"
manifest="$output.sources.json"
trap 'rm -f -- "$temporary" "$checksum.tmp" "$manifest.tmp"' EXIT
source_sha=$(git rev-parse HEAD)
repomix="$root/.cache/codex-mcp/repomix/bin/repomix"
if [[ ! -x $repomix ]]; then
  echo 'Repomix is required. Run scripts/setup/install_repomix.sh first.' >&2
  exit 1
fi

python3 scripts/tooling/repomix_snapshot.py "$manifest.tmp"
"$root/scripts/tooling/node.sh" node "$repomix" --style xml --parsable-style --output "$temporary"
python3 scripts/tooling/repomix_snapshot.py "$manifest.tmp" --bundle "$temporary"
digest=$(sha256sum "$temporary")
printf '%s  %s\n' "${digest%% *}" "${output##*/}" > "$checksum.tmp"
if [[ $(git rev-parse HEAD) != "$source_sha" ]]; then
  echo 'HEAD changed while Repomix was running; rerun for a consistent bundle.' >&2
  exit 1
fi
mv -f -- "$temporary" "$output"
mv -f -- "$checksum.tmp" "$checksum"
mv -f -- "$manifest.tmp" "$manifest"
printf '%s\n' "$source_sha" > "$root/.artifacts/repomix-full.sha"
printf 'Repomix bundle: %s\n' "$output"
