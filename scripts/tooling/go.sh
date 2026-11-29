#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
go_bin="$root/.cache/codex-mcp/gopls/bin"
go_executable="$go_bin/go"
if [[ ! -x $go_executable && ${GITHUB_ACTIONS:-} == true ]]; then
  version=$(awk '$1 == "go" {print $2; exit}' "$root/backend/go.mod")
  ci_go=$(command -v go || true)
  if [[ -n $ci_go && $(GOTOOLCHAIN=local "$ci_go" version) == "go version go$version "* ]]; then
    go_executable=$ci_go
  fi
fi
if [[ ! -x $go_executable ]]; then
  echo 'The workspace Go SDK is required. Run scripts/setup/install_gopls.sh first.' >&2
  exit 1
fi
export PATH="$go_bin:$PATH"
export GOPATH="$root/.cache/gopath"
export GOCACHE="$root/.cache/go-build"
export GOMODCACHE="$root/.cache/go-mod"
mkdir -p "$GOCACHE" "$GOMODCACHE"
export GOTOOLCHAIN=local
exec "$go_executable" "$@"
