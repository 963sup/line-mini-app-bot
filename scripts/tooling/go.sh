#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
source "$root/scripts/tooling/environment.sh"
project_go_environment
go_executable="$go_bin/go"
if [[ ! -x $go_executable && ${GITHUB_ACTIONS:-} == true ]]; then
  ci_go=$(command -v go || true)
  if [[ $ci_go == /* && $("$ci_go" version) == "go version go$go_version "* ]]; then
    go_executable=$ci_go
    export PATH="${ci_go%/*}:$PATH"
  fi
fi
if [[ ! -x $go_executable ]]; then
  bash "$root/scripts/setup/install_gopls.sh" --sdk-only >&2
fi
mkdir -p "$GOCACHE" "$GOMODCACHE"
exec "$go_executable" "$@"
