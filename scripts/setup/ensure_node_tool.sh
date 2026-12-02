# Install or verify a pinned, unscoped CLI in the repository-local npm prefix.
ensure_node_tool() {
  local root=$1 prefix=$2 spec=$3 mode=$4
  local name=${spec%@*} version=${spec##*@} installed=
  local manifest="$prefix/lib/node_modules/$name/package.json"
  if [[ -x "$prefix/bin/$name" && -r "$manifest" ]]; then
    installed=$("$root/scripts/tooling/node.sh" node -p 'require(process.argv[1]).version' "$manifest") || installed=
  fi
  if [[ $mode == --register-only && $installed != "$version" ]]; then
    printf '%s is required in %s before registration.\n' "$spec" "$prefix" >&2
    return 1
  fi
  if [[ $mode == --update || $installed != "$version" ]]; then
    "$root/scripts/tooling/node.sh" npm install --global --prefix "$prefix" --no-audit --no-fund "$spec"
  fi
}
