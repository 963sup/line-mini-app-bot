#!/usr/bin/env bash
set -euo pipefail

setup_dir=$(dirname -- "${BASH_SOURCE[0]}")
failed=()
register() {
  if ! bash "$setup_dir/$1" "${@:2}"; then
    failed+=("$1")
  fi
}

register_remote() {
  local name=$1
  shift
  if ! codex mcp add "$name" "$@"; then
    failed+=("$name")
  fi
}

register_remote github --url https://api.githubcopilot.com/mcp/ --bearer-token-env-var GITHUB_MCP_TOKEN
register register_gopls.sh
register register_graphify.sh
register register_repomix.sh
register install_shadcn.sh --register-only
register install_next_devtools.sh --register-only
register_remote openaiDeveloperDocs --url https://developers.openai.com/mcp
register_remote context7 --url https://mcp.context7.com/mcp

codex mcp list
if (( ${#failed[@]} )); then
  printf 'Registration failed: %s\n' "${failed[@]}" >&2
  exit 1
fi
