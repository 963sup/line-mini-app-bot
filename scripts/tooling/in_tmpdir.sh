#!/usr/bin/env bash
set -euo pipefail

# Run a command in a disposable directory, including any dependencies it installs.
run=$(mktemp -d)
trap 'rm -rf -- "$run"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd "$run" && "$@")
