#!/usr/bin/env bash
# Record the signed summary lifecycle and delivery authority acceptance tests.
set -euo pipefail

cd "$(dirname "$0")/../.."
tests=(TestSummaryWorkerDeliveryAuthority TestSignedSummarySourceLifecycle)
printf -v GO_ACCEPTANCE_TEST '%s\n' "${tests[@]}"
export GO_ACCEPTANCE_TEST
IFS='|'
exec bash scripts/tooling/record_check.sh bash scripts/test/firestore_emulator.sh \
  ./internal/bootstrap -run "^(${tests[*]})$" -count=1
