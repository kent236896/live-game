#!/usr/bin/env bash
set -euo pipefail
base=https://games.kaiwu.host
check() {
  local path=$1 expected=$2 status
  status=$(curl --silent --show-error --max-time 12 -o /dev/null -w '%{http_code}' "$base$path")
  printf '%s %s\n' "$status" "$path"
  [[ "$status" == "$expected" ]] || { echo "预期 HTTP $expected" >&2; exit 1; }
}
if [[ "${1:-}" == --admin ]]; then
  curl --fail --silent --show-error --retry 6 --retry-connrefused --max-time 10 "$base/admin/" -o /dev/null
  check /admin/ 200
  check /admin/api/me 401
  check /api/info 404
  exit 0
fi
curl --fail --silent --show-error --retry 6 --retry-connrefused --max-time 10 "$base/readyz" -o /dev/null
check /readyz 200
check /healthz 200
check /admin/ 200
check /admin/api/me 401
check /api/info 404
