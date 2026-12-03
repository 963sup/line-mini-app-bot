#!/usr/bin/env bash
# Record one local acceptance command. Each attempt owns its directory.
set -euo pipefail

record_check() {
  if (( $# == 0 )); then
    echo "Usage: record_check.sh <command> [arguments...]" >&2
    exit 2
  fi
  snapshot_tool=$(cd "$(dirname "$0")" && pwd)/repomix_snapshot.py
  root=$(git rev-parse --show-toplevel)
  mkdir -p "$root/.artifacts/checks"
  attempt=$(mktemp -d "$root/.artifacts/checks/$(date -u +%Y%m%dT%H%M%SZ).XXXXXXXX")
  echo "Evidence: $attempt" >&2
  {
    printf 'head=%s\ncwd=%q\n' "$(git rev-parse HEAD)" "$PWD"
    printf 'command='
    printf '%q ' "$@"
    printf '\n'
    for setting in SUPPORTED_SHA WORKER_SHA EVENT_SHA FIRESTORE_TEST_PORT MINIAPP_BROWSER_EXPORT LINE_PERF_BASELINE GO_ACCEPTANCE_TEST; do
      if [[ -v $setting ]]; then printf '%s=%q\n' "$setting" "${!setting}"; fi
    done
  } > "$attempt/command"
  git status --short > "$attempt/worktree"
  (cd "$root" && python3 "$snapshot_tool" "$attempt/sources-before.json")
  set +e
  "$@" 2>&1 | tee "$attempt/output.log"
  statuses=("${PIPESTATUS[@]}")
  (cd "$root" && python3 "$snapshot_tool" "$attempt/sources-after.json")
  snapshot_status=$?
  set -e
  source_state=unchanged
  if (( snapshot_status != 0 )); then
    source_state=unavailable
    echo "Unable to capture final source manifest." >&2
  elif ! cmp -s "$attempt/sources-before.json" "$attempt/sources-after.json"; then
    source_state=changed
    echo "Repository inputs changed during this command. See both source manifests." >&2
  fi
  printf 'command=%d\nlog=%d\nsnapshot=%d\nsources=%s\n' "${statuses[0]}" "${statuses[1]}" "$snapshot_status" "$source_state" > "$attempt/result"
  if (( statuses[0] != 0 )); then exit "${statuses[0]}"; fi
  if (( statuses[1] != 0 )); then exit "${statuses[1]}"; fi
  exit "$snapshot_status"
}

record_check "$@"
