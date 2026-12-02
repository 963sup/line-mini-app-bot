#!/usr/bin/env bash
set -euo pipefail

# Run a command in a disposable directory, including any dependencies it installs.
root=$(cd "$(dirname "$0")/../.." && pwd)
temp_root="$root/.cache/tmp"
mkdir -p "$temp_root"
run=$(mktemp -d "$temp_root/tooling.XXXXXXXX")
trap 'rm -rf -- "$run"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd "$run" && pnpm_config_ignore_workspace=true "$@")
