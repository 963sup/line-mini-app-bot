#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
source "$root/scripts/tooling/environment.sh"
project_go_environment
bin="$go_tools_bin"
sdk="${go_bin%/bin}"
readonly gopls_package="golang.org/x/tools/gopls@$gopls_version"
if (( $# > 1 )) || [[ $# == 1 && $1 != --update && $1 != --sdk-only ]]; then
  echo "Usage: $0 [--update|--sdk-only]" >&2
  exit 2
fi

temp_root="$root/.cache/tmp"
mkdir -p "$temp_root"
tmp=$(mktemp -d "$temp_root/gopls.XXXXXXXX")
cleanup() {
  chmod -R u+w "$tmp"
  rm -rf -- "$tmp"
}
trap cleanup EXIT
mkdir -p "$bin"
exec 9>"$cache/.go-sdk-install.lock"
flock 9
if [[ ! -x "$sdk/bin/go" ]]; then
  case "$(uname -sm)" in
    'Linux x86_64') platform=linux-amd64 ;;
    'Linux aarch64') platform=linux-arm64 ;;
    *) echo "Install Go $go_version for this platform first." >&2; exit 1 ;;
  esac
  archive="go$go_version.$platform.tar.gz"
  digest=$(curl -fsSL 'https://go.dev/dl/?mode=json&include=all' |
    jq -er --arg file "$archive" '.[] | .files[] | select(.filename == $file) | .sha256')
  curl -fsSL "https://dl.google.com/go/$archive" -o "$tmp/sdk.tgz"
  echo "$digest  $tmp/sdk.tgz" | sha256sum -c -
  tar -xzf "$tmp/sdk.tgz" --no-same-owner --no-same-permissions -C "$tmp"
  test ! -e "$sdk"
  mv -T "$tmp/go" "$sdk"
fi
ln -sfn "$sdk/bin/go" "$bin/go"
[[ $("$bin/go" version) == "go version go$go_version "* ]]

[[ ${1:-} != --sdk-only ]] || exit 0

if [[ ${1:-} == --update ]] || [[ ! -x "$bin/gopls" ]] || [[ $("$bin/gopls" version) != "golang.org/x/tools/gopls $gopls_version" ]]; then
  GOBIN="$tmp/bin" \
    "$root/scripts/tooling/go.sh" install "$gopls_package"
  mv -fT "$tmp/bin/gopls" "$bin/gopls"
fi
"$bin/gopls" version
"$bin/gopls" help mcp >/dev/null
