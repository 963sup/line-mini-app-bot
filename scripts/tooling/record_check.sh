#!/usr/bin/env bash
# Record one local acceptance command. Each attempt owns its directory.
set -euo pipefail

record_check() {
  if (( $# == 0 )); then
    echo "Usage: record_check.sh <command> [arguments...]" >&2
    exit 2
  fi
  snapshot_tool=$(cd "$(dirname "$0")" && pwd)/worktree_snapshot.py
  root=$(git rev-parse --show-toplevel)
  if [[ $1 == --check-evidence ]]; then
    if (( $# != 2 )); then echo "Usage: record_check.sh --check-evidence <attempt-directory>" >&2; exit 2; fi
    evidence=$2
    if [[ ! -f "$evidence/result" ]] || ! cmp -s "$evidence/result" <(printf 'command=0\nlog=0\nsnapshot=0\nsources=unchanged\n'); then
      echo "Attempt has no successful, stable result: $evidence" >&2
      exit 1
    fi
    if ! (cd "$evidence" && sha256sum -- command worktree output.log sources-before.json sources-after.json | cmp - checksums) ||
        ! cmp -s "$evidence/sources-before.json" "$evidence/sources-after.json"; then
      echo "Evidence is incomplete or inconsistent: $evidence" >&2
      exit 1
    fi
    current=$(mktemp)
    trap 'rm -f -- "$current"' EXIT
    (cd "$root" && python3 "$snapshot_tool" "$current")
    if ! cmp -s "$current" "$evidence/sources-after.json"; then
      echo "Recorded sources differ from the current worktree: $evidence" >&2
      exit 1
    fi
    exit 0
  fi
  mkdir -p "$root/.artifacts/checks"
  attempt=$(mktemp -d "$root/.artifacts/checks/$(date -u +%Y%m%dT%H%M%SZ).XXXXXXXX")
  echo "Evidence: $attempt" >&2
  head=$(git rev-parse HEAD)
  {
    printf 'head=%s\ncwd=%q\n' "$head" "$PWD"
    printf 'command='
    printf '%q ' "$@"
    printf '\n'
    for setting in VERIFY_RUNTIME VERIFY_PLAN FIRESTORE_TEST_PORT CANDIDATE_TEST_PORT MINIAPP_BROWSER_EXPORT LINE_PERF_BASELINE GO_ACCEPTANCE_TEST; do
      if [[ -v $setting ]]; then printf '%s=%q\n' "$setting" "${!setting}"; fi
    done
  } > "$attempt/command"
  git status --short > "$attempt/worktree"
  (cd "$root" && python3 "$snapshot_tool" "$attempt/sources-before.json")
  retry_tool="$(dirname "$snapshot_tool")/check_retry.py"
  identity=$(python3 "$retry_tool" identity "$attempt")
  mkdir -p "$root/.artifacts/check-locks"
  exec 9>"$root/.artifacts/check-locks/$identity.lock"
  if ! flock -n 9; then
    echo "An identical acceptance command is running. See concurrent attempt evidence." >&2
    printf 'not_executed=identical_attempt_running\n' > "$attempt/disposition"
    exit 75
  fi
  python3 "$retry_tool" register "$attempt" "$identity"
  set +e
  CHECK_EVIDENCE_DIR="$attempt" "$@" 9>&- 2>&1 | tee "$attempt/output.log"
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
  if (( statuses[0] == 0 && statuses[1] == 0 && snapshot_status == 0 )) && [[ $source_state == unchanged ]]; then
    (cd "$attempt" && sha256sum -- command worktree output.log sources-before.json sources-after.json > checksums)
  fi
  printf 'command=%d\nlog=%d\nsnapshot=%d\nsources=%s\n' "${statuses[0]}" "${statuses[1]}" "$snapshot_status" "$source_state" > "$attempt/result.pending"
  mv -- "$attempt/result.pending" "$attempt/result"
  if (( statuses[0] != 0 )); then exit "${statuses[0]}"; fi
  if (( statuses[1] != 0 )); then exit "${statuses[1]}"; fi
  if (( snapshot_status != 0 )); then exit "$snapshot_status"; fi
  if [[ $source_state == changed ]]; then exit 1; fi
  exit 0
}

record_check "$@"
