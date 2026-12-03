#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
source "$root/scripts/tooling/runtime-versions.sh"
target=${1:-all}
case "$target" in
  all|node|pnpm) ;;
  *) echo "Usage: $0 [all|node|pnpm]" >&2; exit 2 ;;
esac
case "$(uname -sm)" in
  'Linux x86_64') node_arch=x64; uv_arch=x86_64 ;;
  'Linux aarch64') node_arch=arm64; uv_arch=aarch64 ;;
  *) echo 'Unsupported runtime platform.' >&2; exit 1 ;;
esac
cache="$root/.cache/codex-mcp"
mkdir -p "$cache"
exec 9>"$cache/.runtime-install.lock"
flock 9
stage=$(mktemp -d "$cache/.runtime-install.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
cd "$stage"

if [[ ! -x "$cache/node-$node_version/bin/node" ]]; then
  archive="node-v$node_version-linux-$node_arch.tar.xz"
  base="https://nodejs.org/dist/v$node_version"
  curl -fsSLO "$base/$archive"
  curl -fsSLO "$base/SHASUMS256.txt"
  awk -v file="$archive" '$2 == file {print}' SHASUMS256.txt | sha256sum -c -
  tar -xJf "$archive" --no-same-owner --no-same-permissions
  mv -T "node-v$node_version-linux-$node_arch" "$cache/node-$node_version"
fi

[[ $target != node ]] || exit 0

if [[ $target == all && ! -x "$cache/uv-$uv_version/uv" ]]; then
  directory="uv-$uv_arch-unknown-linux-gnu"
  archive="$directory.tar.gz"
  base="https://github.com/astral-sh/uv/releases/download/$uv_version"
  curl -fsSLO "$base/$archive"
  curl -fsSLO "$base/$archive.sha256"
  sha256sum -c "$archive.sha256"
  tar -xzf "$archive" --no-same-owner --no-same-permissions
  mv -T "$directory" "$cache/uv-$uv_version"
fi

cd "$root"
export PATH="$cache/node-$node_version/bin:$PATH"
export npm_config_cache="$root/.cache/npm"
pnpm_package=$(sed -n 's/^[[:space:]]*"packageManager": "\(pnpm@[^"]*\)".*/\1/p' "$root/package.json")
[[ $pnpm_package == pnpm@* ]]
if [[ ! -x "$cache/$pnpm_package/bin/pnpm" ]]; then
  "$cache/node-$node_version/bin/npm" install --global --prefix "$stage/$pnpm_package" \
    --no-audit --no-fund "$pnpm_package"
  mv -T "$stage/$pnpm_package" "$cache/$pnpm_package"
fi
[[ $target == all ]] || exit 0
"$cache/node-$node_version/bin/node" --version
"$cache/$pnpm_package/bin/pnpm" --version
"$cache/uv-$uv_version/uv" --version

if [[ $target == all && ${GITHUB_ACTIONS:-} != true && ${UV_OFFLINE:-0} != 1 ]]; then
  python3 "$root/scripts/release/check_release.py" --sync-contract-window
fi
