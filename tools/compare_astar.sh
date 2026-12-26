#!/usr/bin/env bash
# Historical experiment only. Requires archived binaries not included in this repository.
set -euo pipefail
data=${OSR_DATA:-../../data/osr-extract}
pids=()
ports=()
cleanup_servers() {
  for pid in "${pids[@]}"; do kill -TERM "$pid" 2>/dev/null || true; done
  wait || true
}
trap cleanup_servers EXIT
start_server() {
  local port="$1" executable="$2"
  shift 2
  GOMAXPROCS=20 "$executable" -data "$data" -listen "127.0.0.1:$port" "$@" &
  pids+=("$!")
  ports+=("$port")
}
if [[ "${FIXED_SECTORS:-}" = 8 ]]; then
  for workers in 1 2 4 8; do
    start_server "$((18800 + workers))" "$2" -sectors 8 -workers "$workers"
  done
else
  start_server 18700 "$1" -workers 2
  start_server 18701 "$2" -sectors 2 -workers 1
  for count in 2 4 8 16; do
    start_server "$((18700 + count))" "$2" -sectors "$count" -workers "$count"
  done
fi
for i in "${!ports[@]}"; do
  curl --noproxy '*' -fs --retry 60 --retry-connrefused --retry-delay 1 \
    "http://127.0.0.1:${ports[i]}/api/isodistance/health" >/dev/null
  kill -0 "${pids[i]}"
done
python3 tools/benchmark.py --ports "${ports[@]}" --distances 3000 10000 50000 --output "${3:-timings-astar.csv}"
