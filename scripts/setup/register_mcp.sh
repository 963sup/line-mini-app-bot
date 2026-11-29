#!/usr/bin/env bash
set -euo pipefail

setup_dir=$(dirname -- "${BASH_SOURCE[0]}")
failed=()
register() {
  if ! bash "$setup_dir/$1" "${@:2}"; then
    failed+=("$1")
  fi
}

register register_github.sh
register register_gopls.sh
register register_graphify.sh
register register_repomix.sh
register install_shadcn.sh --register-only
register install_next_devtools.sh --register-only
register register_openai_developer_docs.sh
register register_context7.sh

codex mcp list
if (( ${#failed[@]} )); then
  printf 'Registration failed: %s\n' "${failed[@]}" >&2
  exit 1
fi
