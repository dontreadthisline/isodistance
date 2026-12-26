#!/usr/bin/env bash
# Historical experiment only. Requires archived binaries not included in this repository.
set -euo pipefail
binary=${BINARY:?Set BINARY to the historical executable}
data=${OSR_DATA:-../../data/osr-extract}
pids=()
ports=()
cleanup_scaling_servers() {
  for pid in "${pids[@]}"; do kill -TERM "$pid" 2>/dev/null || true; done
  wait || true
}
trap cleanup_scaling_servers EXIT
start_scaling_server() {
  local port="$1" procs="$2" workers="$3"
  GOMAXPROCS="$procs" "$binary" -data "$data" -workers "$workers" -listen "127.0.0.1:$port" &
  pids+=("$!")
  ports+=("$port")
}
# Vary workers at fixed GOMAXPROCS, then vary GOMAXPROCS at fixed workers.
start_scaling_server 18501 20 1
start_scaling_server 18502 20 2
start_scaling_server 18504 20 4
start_scaling_server 18508 20 8
start_scaling_server 18516 20 16
start_scaling_server 18601 1 2
start_scaling_server 18602 2 2
start_scaling_server 18604 4 2
for i in "${!ports[@]}"; do
  curl --noproxy '*' -fs --retry 15 --retry-connrefused --retry-delay 1 \
    "http://127.0.0.1:${ports[i]}/api/isodistance/health" >/dev/null
  kill -0 "${pids[i]}"
done
python3 tools/benchmark.py --ports "${ports[@]}" --distances 3000 10000 50000 --output "${1:-timings-local.csv}"
