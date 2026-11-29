#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
if command -v gcloud >/dev/null 2>&1; then
  exec gcloud version
fi

readonly sdk_version="594.0.1"
install_root="${1:-$root/.cache/codex-mcp}"
sdk_dir="$install_root/google-cloud-sdk"
config_dir=${CLOUDSDK_CONFIG:-$root/.cache/gcloud-config}

report_installation() {
  install -d -m 700 "$config_dir"
  CLOUDSDK_CONFIG="$config_dir" "$sdk_dir/bin/gcloud" version
  printf 'Add to PATH for this shell: export PATH=%q:"$PATH"\n' "$sdk_dir/bin"
}

if [[ -x "$sdk_dir/bin/gcloud" ]]; then
  report_installation
  exit 0
fi

if [[ -e "$sdk_dir" ]]; then
  printf 'Existing Google Cloud CLI directory is incomplete: %s\n' "$sdk_dir" >&2
  printf 'Move or remove that directory, then rerun this installer.\n' >&2
  exit 1
fi

if [[ "$(uname -s)" != Linux ]]; then
  printf 'This installer supports Linux. See https://docs.cloud.google.com/sdk/docs/install-sdk\n' >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64)
    archive="google-cloud-cli-${sdk_version}-linux-x86_64.tar.gz"
    archive_sha256=8fc798fd0638428551f80277a568112d08afcf9cafd967d1cf39ae0918df2a1d
    ;;
  aarch64|arm64)
    archive="google-cloud-cli-${sdk_version}-linux-arm.tar.gz"
    archive_sha256=ab9d36381e5e1de6efb4969ffa71d5c9b4765b7d4a534542dcb0360c062fbbe6
    ;;
  *) printf 'Unsupported Linux CPU architecture: %s\n' "$(uname -m)" >&2; exit 1 ;;
esac

for required_command in curl mktemp sha256sum tar; do
  if ! command -v "$required_command" >/dev/null 2>&1; then
    printf 'Required command is not available: %s\n' "$required_command" >&2
    exit 1
  fi
done

mkdir -p -- "$install_root"
install_root="$(cd -- "$install_root" && pwd -P)"
sdk_dir="$install_root/google-cloud-sdk"
stage="$(mktemp -d "$install_root/.gcloud-install.XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT

curl --fail --silent --show-error --location --retry 3 \
  --connect-timeout 20 --max-time 600 \
  --proto '=https' --proto-redir '=https' \
  --output "$stage/$archive" \
  "https://dl.google.com/dl/cloudsdk/channels/rapid/downloads/$archive"
printf '%s  %s\n' "$archive_sha256" "$stage/$archive" | sha256sum --check --status
tar -xzf "$stage/$archive" --no-same-owner --no-same-permissions -C "$stage"
CLOUDSDK_CONFIG="$stage/config" "$stage/google-cloud-sdk/install.sh" \
  --quiet \
  --usage-reporting=false \
  --command-completion=false \
  --path-update=false
CLOUDSDK_CONFIG="$stage/config" "$stage/google-cloud-sdk/bin/gcloud" version >/dev/null
mv --no-clobber --no-target-directory -- "$stage/google-cloud-sdk" "$sdk_dir"
report_installation
