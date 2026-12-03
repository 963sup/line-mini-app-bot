#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

if (( $# )); then
  echo "Usage: verify.sh" >&2
  exit 2
fi

pnpm api:check
pnpm --filter @repo/backend lint
python3 scripts/check/check_config.py --only build
python3 scripts/test/test_release_gate.py
python3 scripts/test/test_verification_evidence.py
python3 scripts/test/test_worktree_snapshot.py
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
FRONTEND_DIR="$MINIAPP_BROWSER_EXPORT" bash scripts/test/check_candidate_contract.sh
scripts/tooling/go.sh -C backend list ./... > "$results/packages"
bash scripts/test/firestore_emulator.sh -json ./... | tee "$results/go-results"
python3 scripts/check/check_go_test_results.py "$results/go-results" "$results/packages"
scripts/tooling/go.sh -C backend vet ./...
scripts/tooling/go.sh -C backend build ./...
pnpm docs:check
