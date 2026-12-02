#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
skill=.agents/skills/repomix-explorer/SKILL.md
if [[ -s $skill ]]; then
  printf 'Using the project Skill at %s\n' "$skill"
  exit 0
fi
if ! git ls-files --error-unmatch -- "$skill" >/dev/null 2>&1; then
  printf 'Project Skill missing from the working tree and index: %s\n' "$skill" >&2
  exit 1
fi
# checkout-index without --force preserves an existing file, including local edits.
git checkout-index -- "$skill"
test -s "$skill"
