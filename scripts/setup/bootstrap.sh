#!/usr/bin/env bash
set -euo pipefail
export CI=true

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$root"
test "$(git rev-parse --show-toplevel)" = "$root"

bash scripts/setup/install_runtimes.sh
bash scripts/setup/install_gopls.sh
bash scripts/setup/install_graphify.sh
bash scripts/setup/install_shadcn.sh --install-only
bash scripts/setup/install_next_devtools.sh --install-only

scripts/tooling/node.sh pnpm install --frozen-lockfile
scripts/tooling/go.sh -C backend mod download
scripts/tooling/go.sh -C backend mod verify

source "$root/scripts/tooling/runtime-versions.sh"
tool_bin="$root/.cache/codex-mcp/gopls/bin"
export GOBIN="$tool_bin"
for tool in \
  golang.org/x/tools/cmd/deadcode@v0.53.0 \
  golang.org/x/tools/cmd/ssadump@v0.53.0 \
  golang.org/x/tools/cmd/callgraph@v0.53.0 \
  github.com/oasdiff/oasdiff@"$oasdiff_version" \
  mvdan.cc/gofumpt@v0.12.0 \
  golang.org/x/vuln/cmd/govulncheck@v1.10.0
do
  scripts/tooling/go.sh install "$tool"
  executable=${tool##*/}
  test -x "$tool_bin/${executable%@*}"
done

# Warm the versioned Go commands used by lint and contract generation.
scripts/tooling/node.sh pnpm --filter @repo/backend lint --help >/dev/null
scripts/tooling/node.sh pnpm exec node scripts/generate/api_generate.mts --check

qa="$root/.cache/qa"
if [[ ! -x "$qa/bin/python" ]]; then
  scripts/tooling/run uv venv --managed-python "$qa"
fi
scripts/tooling/run uv pip sync --python "$qa/bin/python" scripts/setup/qa-requirements.txt
if ! command -v chromium >/dev/null; then
  PLAYWRIGHT_BROWSERS_PATH="$root/.cache/ms-playwright" "$qa/bin/playwright" install chromium
fi
bash scripts/test/firestore_emulator.sh --install-only

# The official Go database index includes its publication time. Publish a complete
# snapshot and keep one generation after setup; an interrupted download is disposable.
cache="$root/.cache/go-vulndb"
mkdir -p "$cache"
(
  flock 9
  stage=$(mktemp -d "$cache/download.XXXXXXXX")
  trap 'rm -rf -- "$stage"' EXIT
  curl -fsSL --retry 2 https://vuln.go.dev/vulndb.zip -o "$stage/db.zip"
  revision=$(sha256sum "$stage/db.zip" | cut -d' ' -f1)
  if [[ ! -d "$cache/$revision" ]]; then
    unzip -q "$stage/db.zip" -d "$stage/db"
    test -s "$stage/db/index/modules.json"
    mv "$stage/db" "$cache/$revision"
  fi
  ln -s "$revision" "$stage/current"
  mv -Tf "$stage/current" "$cache/current"
  find "$cache" -mindepth 1 -maxdepth 1 -type d -regextype posix-extended \
    -regex '.*/[0-9a-f]{64}' ! -name "$revision" -exec rm -rf -- {} +
) 9>"$cache/update.lock"

(cd backend && ../scripts/tooling/run gopls stats >/dev/null)
scripts/tooling/run graphify update .
scripts/tooling/run uv run --script scripts/test/check_local_mcp.py

git status --short --branch
