#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
scripts/tooling/node.sh npx --yes skills add yamadashy/repomix --skill repomix-explorer --agent codex --yes
