#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
go_bin="$root/.cache/codex-mcp/gopls/bin"
if [[ -x "$go_bin/go" ]]; then
  export PATH="$go_bin:$PATH"
fi
export GOPATH="$root/.cache/gopath"
export GOCACHE="$root/.cache/go-build"
export GOMODCACHE="$root/.cache/go-mod"
mkdir -p "$GOCACHE" "$GOMODCACHE"
exec go "$@"
