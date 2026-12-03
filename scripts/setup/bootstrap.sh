#!/usr/bin/env bash
set -euo pipefail
export CI=true

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$repo"
test "$(git rev-parse --show-toplevel)" = "$repo"

bash scripts/setup/install_runtimes.sh
bash scripts/setup/install_gopls.sh
bash scripts/setup/install_graphify.sh
bash scripts/setup/install_repomix.sh
bash scripts/setup/install_shadcn.sh --install-only
bash scripts/setup/install_next_devtools.sh --install-only

scripts/tooling/node.sh pnpm install --frozen-lockfile
scripts/tooling/go.sh -C backend mod download
scripts/tooling/go.sh -C backend mod verify

tool_bin="$repo/.cache/codex-mcp/gopls/bin"
export GOBIN="$tool_bin"
for tool in \
  golang.org/x/tools/cmd/goimports@v0.53.0 \
  golang.org/x/vuln/cmd/govulncheck@v1.10.0 \
  honnef.co/go/tools/cmd/staticcheck@v0.8.2 \
  github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
do
  scripts/tooling/go.sh install "$tool"
  executable=${tool##*/}
  test -x "$tool_bin/${executable%@*}"
done

python3 scripts/test/check_local_mcp.py

git status --short --branch
