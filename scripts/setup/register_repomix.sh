#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
repomix="$root/.cache/codex-mcp/repomix/bin/repomix"
bash "$root/scripts/setup/install_repomix.sh" --register-only >&2
printf -v launch 'cd %q && exec %q node %q --mcp --sandbox %q' "$root" "$root/scripts/tooling/node.sh" "$repomix" "$root"
codex mcp add repomix -- bash -lc "$launch"
