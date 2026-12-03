#!/usr/bin/env bash
# Record the signed summary lifecycle and delivery authority acceptance tests.
set -euo pipefail

cd "$(dirname "$0")/../.."
exec bash scripts/tooling/record_check.sh bash scripts/test/firestore_emulator.sh \
  ./internal/bootstrap -run '^(TestSummaryWorkerDeliveryAuthority|TestSignedSummarySourceLifecycle)$' -count=1
