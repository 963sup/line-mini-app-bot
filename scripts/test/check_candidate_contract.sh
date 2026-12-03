#!/usr/bin/env bash
# Check the read-only candidate route against the checked-out OpenAPI schema.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
temp=$(mktemp -d)
pid=
cleanup() {
  if [[ -n $pid ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf -- "$temp"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export FRONTEND_DIR="${FRONTEND_DIR:-$root/frontend/miniapp/out}"
export PORT="${CANDIDATE_TEST_PORT:-18081}"
[[ $PORT =~ ^[1-9][0-9]{0,4}$ && $PORT -le 65535 ]]
if (echo >"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then
  echo "Port $PORT is in use; select a free CANDIDATE_TEST_PORT." >&2
  exit 1
fi
"$root/scripts/tooling/go.sh" -C "$root/backend" build -o "$temp/server" .
cd "$temp"
RUNTIME_EXECUTION_ROLE=candidate LINE_MINI_APP_ENV=developing \
  LINE_MINI_APP_DEVELOPING_CHANNEL_ID=123 LINE_MINI_APP_DEVELOPING_LIFF_ID=123-local \
  LINE_MINI_APP_DEVELOPING_ENDPOINT_URL=https://example.test ./server >server.log 2>&1 &
pid=$!
url="http://127.0.0.1:$PORT"
export PATH="$root/.cache/qa/bin:$PATH"
for (( attempt=0; attempt<50; attempt++ )); do
  if ! kill -0 "$pid" 2>/dev/null; then cat server.log >&2; exit 1; fi
  if curl --noproxy '*' -fsS --max-time 1 "$url/api/v1/miniapp/config" >/dev/null 2>&1; then
    st run "$root/api/contract/openapi.yaml" --url "$url" --include-name 'GET /api/v1/miniapp/config' \
      --mode positive --phases fuzzing --max-examples 1
    exit 0
  fi
  sleep 0.2
done
cat server.log >&2
echo "Candidate readiness timed out on $url." >&2
exit 1
