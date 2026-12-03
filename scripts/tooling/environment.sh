# Source with root set to the absolute repository directory.
source "$root/scripts/tooling/runtime-versions.sh"
cache="$root/.cache/codex-mcp"
go_version=$(awk '$1 == "go" {print $2; exit}' "$root/backend/go.mod")
go_bin="$cache/go-$go_version/bin"
go_tools_bin="$cache/gopls/bin"
node_bin="$cache/node-$node_version/bin"
pnpm_package=$(sed -n 's/^[[:space:]]*"packageManager": "\(pnpm@[^"]*\)".*/\1/p' "$root/package.json")
pnpm_bin="$cache/$pnpm_package/bin"

# Empty and relative entries depend on the working directory of each child.
project_path="$go_bin:$go_tools_bin:$node_bin:$pnpm_bin:$root/node_modules/.bin:$cache/graphify/bin"
IFS=: read -r -a inherited_path <<< "${PATH:-}"
for directory in "${inherited_path[@]}"; do
  [[ $directory == /* ]] || continue
  case ":$project_path:" in
    *":$directory:"*) ;;
    *) project_path+=":$directory" ;;
  esac
done
export PATH="$project_path"
unset project_path inherited_path directory

project_go_environment() {
  export GOTOOLCHAIN=local
  export GOPATH="${GOPATH:-$root/.cache/gopath}"
  export GOCACHE="${GOCACHE:-$root/.cache/go-build}"
  export GOMODCACHE="${GOMODCACHE:-$root/.cache/go-mod}"
}
