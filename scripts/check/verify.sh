#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

check() {
  [[ "$2" =~ ^[0-9a-f]{40}$ ]]
  git merge-base --is-ancestor "$2" HEAD
  pnpm api:compat --audience "$1" --base "$2"
}
tag=$(git for-each-ref --merged=HEAD --sort=-version:refname --format='%(objecttype) %(refname:short)' refs/tags |
  awk '$1 == "tag" && $2 ~ /^v[0-9]+\.[0-9]+\.[0-9]+$/ && !found { print $2; found=1 }')
public_base=${SUPPORTED_SHA:-${EVENT_SHA:-}}
if [[ -z $public_base ]]; then
  echo 'Set SUPPORTED_SHA to the supported public contract commit.' >&2
  exit 2
fi
pnpm api:check
check public "$public_base"
if [[ -n "$tag" ]]; then
  published=$(git rev-parse --verify "$tag^{commit}")
  if [[ "$published" != "$public_base" ]]; then check public "$published"; fi
fi
check worker "${WORKER_SHA:-$public_base}"

python3 scripts/check/check_config.py --only build
python3 scripts/test/test_release_gate.py
python3 scripts/test/test_verification_evidence.py
pnpm --filter @repo/miniapp check
pnpm --filter @repo/miniapp test
pnpm --filter @repo/miniapp build

temp_root="$PWD/.cache/tmp"
mkdir -p "$temp_root"
results=$(mktemp -d "$temp_root/verify.XXXXXXXX")
trap 'rm -rf -- "$results"' EXIT
export MINIAPP_BROWSER_EXPORT="$PWD/frontend/miniapp/out"
scripts/tooling/go.sh -C backend list ./... > "$results/packages"
bash scripts/test/firestore_emulator.sh -json ./... | tee "$results/go-results"
python3 scripts/check/check_go_test_results.py "$results/go-results" "$results/packages"
scripts/tooling/go.sh -C backend vet ./...
scripts/tooling/go.sh -C backend build ./...
pnpm docs:check
