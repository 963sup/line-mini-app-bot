#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

check() {
  if ! [[ "$2" =~ ^[0-9a-f]{40}$ ]] || ! git merge-base --is-ancestor "$2" HEAD; then
    echo "Invalid $1 contract baseline: expected an ancestor commit with a full SHA." >&2
    return 2
  fi
  local report="$reports/$1-$2.json"
  local status=0
  node scripts/contract/check_compatibility.mts --audience "$1" --base "$2" --review-report > "$report.partial" || status=$?
  if ! python3 -m json.tool "$report.partial" > /dev/null; then
    echo "Contract review report incomplete: $report.partial" >&2
    if (( status != 0 )); then return "$status"; fi
    return 1
  fi
  mv "$report.partial" "$report" || return 1
  echo "Contract review: $report"
  return "$status"
}
tag=$(git for-each-ref --merged=HEAD --sort=-version:refname --format='%(objecttype) %(refname:short)' refs/tags |
  awk '$1 == "tag" && $2 ~ /^v[0-9]+\.[0-9]+\.[0-9]+$/ && !found { print $2; found=1 }')
public_base=${SUPPORTED_SHA:-}
if [[ -z $public_base ]]; then
  echo 'Set SUPPORTED_SHA to the supported public contract commit.' >&2
  exit 2
fi
if [[ -n ${CHECK_EVIDENCE_DIR:-} ]]; then
  reports="$CHECK_EVIDENCE_DIR"
else
  mkdir -p .artifacts/checks
  reports=$(mktemp -d .artifacts/checks/contracts.XXXXXXXX)
fi
pnpm api:check
contract_status=0
check public "$public_base" || contract_status=$?
if [[ -n "$tag" ]]; then
  published=$(git rev-parse --verify "$tag^{commit}")
  if [[ "$published" != "$public_base" ]]; then check public "$published" || contract_status=$?; fi
fi
check worker "${WORKER_SHA:-$public_base}" || contract_status=$?
if (( contract_status != 0 )); then exit "$contract_status"; fi

python3 scripts/check/check_config.py --only build
python3 scripts/test/test_release_gate.py
python3 scripts/test/test_verification_evidence.py
python3 scripts/test/test_repomix_snapshot.py
python3 scripts/test/test_check_retry.py
python3 scripts/test/test_miniapp_export.py
pnpm --filter @repo/miniapp check
pnpm --filter @repo/miniapp test

temp_root="$PWD/.cache/tmp"
mkdir -p "$temp_root"
results=$(mktemp -d "$temp_root/verify.XXXXXXXX")
trap 'rm -rf -- "$results"' EXIT
export MINIAPP_BROWSER_EXPORT="$results/miniapp"
MINIAPP_BUILD_SNAPSHOT="$MINIAPP_BROWSER_EXPORT" pnpm --filter @repo/miniapp build
scripts/tooling/go.sh -C backend list ./... > "$results/packages"
bash scripts/test/firestore_emulator.sh -json ./... | tee "$results/go-results"
python3 scripts/check/check_go_test_results.py "$results/go-results" "$results/packages"
scripts/tooling/go.sh -C backend vet ./...
scripts/tooling/go.sh -C backend build ./...
pnpm docs:check
