#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
sdk="$root/.cache/codex-mcp/google-cloud-sdk/bin/gcloud"
if [[ ! -x "$sdk" ]]; then
  sdk=$(command -v gcloud) || {
    echo 'Run bash scripts/setup/install_gcloud.sh first.' >&2
    exit 1
  }
fi

export CLOUDSDK_CONFIG="$root/.cache/gcloud-config"
install -d -m 700 "$CLOUDSDK_CONFIG"
exec "$sdk" "$@"
