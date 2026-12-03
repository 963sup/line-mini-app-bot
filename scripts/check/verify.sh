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
  if ! python3 - "$report.partial" "$1" "$2" "$(git rev-parse HEAD)" "$status" <<'PYTHON'
import json
import sys

path, audience, base, head, status = sys.argv[1:]
with open(path) as source:
    result = json.load(source)
if (result.get("schemaVersion"), result.get("baseCommit"), result.get("candidateHead")) != (1, base, head):
    sys.exit("Report does not match the verification baseline or candidate")
reports = result.get("reports")
if not isinstance(reports, list) or len(reports) != 1 or reports[0].get("audience") != audience:
    sys.exit("Report does not match the verification audience")
changes = reports[0].get("changes")
if not isinstance(changes, list) or any(c.get("gate") not in ("approved", "compatible", "pending") for c in changes):
    sys.exit("Invalid contract change evidence")
if status == "0" and any(c["gate"] == "pending" for c in changes):
    sys.exit("Successful check reported pending contract changes")
PYTHON
  then
    echo "Contract review report incomplete: $report.partial" >&2
    if (( status != 0 )); then return "$status"; fi
    return 1
  fi
  mv "$report.partial" "$report" || return 1
  echo "Contract review: $report"
  return "$status"
}
contracts() {
  local reports tag published status=0
  if [[ -n ${CHECK_EVIDENCE_DIR:-} ]]; then
    reports="$CHECK_EVIDENCE_DIR"
    mkdir -p "$reports"
  else
    mkdir -p .artifacts/checks
    reports=$(mktemp -d .artifacts/checks/contracts.XXXXXXXX)
  fi
  tag=$(git for-each-ref --merged=HEAD --sort=-version:refname --format='%(objecttype) %(refname:short)' refs/tags |
    awk '$1 == "tag" && $2 ~ /^v[0-9]+\.[0-9]+\.[0-9]+$/ && !found { print $2; found=1 }')

  if [[ -n ${SUPPORTED_SHA:-} ]]; then
    check public "$SUPPORTED_SHA" || status=$?
  else
    echo 'Set SUPPORTED_SHA to the supported public contract commit.' >&2
    status=2
  fi
  if [[ -n $tag ]]; then
    published=$(git rev-parse --verify "$tag^{commit}")
    if [[ $published != "${SUPPORTED_SHA:-}" ]]; then
      check public "$published" || status=$?
    fi
  fi
  if [[ -n ${WORKER_SHA:-} ]]; then
    check worker "$WORKER_SHA" || status=$?
  else
    echo 'Set WORKER_SHA to the supported worker contract commit.' >&2
    status=2
  fi
  return "$status"
}

if (( $# > 1 )); then
  echo 'Usage: verify.sh [all|engineering|contracts]' >&2
  exit 2
fi
case ${1:-all} in
  all)
    engineering_status=0
    contract_status=0
    bash scripts/check/verify.sh engineering || engineering_status=$?
    bash scripts/check/verify.sh contracts || contract_status=$?
    echo "Verification: engineering=$engineering_status contracts=$contract_status"
    if (( engineering_status != 0 )); then exit "$engineering_status"; fi
    exit "$contract_status"
    ;;
  contracts) contracts; exit ;;
  engineering) ;;
  *) echo 'Usage: verify.sh [all|engineering|contracts]' >&2; exit 2 ;;
esac

pnpm api:check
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
