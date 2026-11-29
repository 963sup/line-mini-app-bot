#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
gopls_bin=${GOPLS_BIN:-$root/.cache/codex-mcp/gopls/bin/gopls}
if [[ ! -x "$root/.cache/codex-mcp/gopls/bin/go" ]]; then
  echo 'The workspace Go SDK is required. Run scripts/setup/install_gopls.sh first.' >&2
  exit 1
fi
if [[ ! -x $gopls_bin ]] || ! "$gopls_bin" help mcp >/dev/null 2>&1; then
	echo 'gopls MCP support is required. Run scripts/setup/install_gopls.sh first.' >&2
	exit 1
fi
mkdir -p "$root/.cache/go-build" "$root/.cache/go-mod" "$root/.cache/gopath"
printf -v launch 'cd %q && export PATH=%q:$PATH && exec %q mcp' \
  "$root" "$root/.cache/codex-mcp/gopls/bin" "$gopls_bin"
codex mcp add gopls \
  --env GOTOOLCHAIN=local \
  --env "GOCACHE=$root/.cache/go-build" \
  --env "GOMODCACHE=$root/.cache/go-mod" \
  --env "GOPATH=$root/.cache/gopath" \
  -- bash -lc "$launch"
