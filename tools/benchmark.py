"""Compare local HTTP servers with identical, interleaved requests and no result cache."""

import argparse
import csv
from http.client import HTTPConnection
import json
import math
from statistics import median
import time


def query(client, body):
    start = time.perf_counter_ns()
    client.request("POST", "/api/isodistance", body, {"Content-Type": "application/json"})
    response = client.getresponse()
    raw = response.read()
    elapsed = (time.perf_counter_ns() - start) / 1e6
    if response.status != 200:
        raise RuntimeError((response.status, raw[:200]))
    data = json.loads(raw)
    internal = data["metadata"].pop("elapsed_ms")
    data["metadata"].pop("clip_workers", None)
    return data, elapsed, internal


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ports", nargs="+", type=int, default=[8500, 8501, 8502])
    parser.add_argument("--baseline-port", type=int, help="old server in --ports, compare all geometry except samples")
    parser.add_argument("--rounds", type=int, default=20)
    parser.add_argument("--warmup", type=int, default=2)
    parser.add_argument("--distances", nargs="+", type=int, default=[500, 3000, 10000, 50000])
    parser.add_argument("--origin", nargs=2, type=float, default=[116.42, 39.93])
    parser.add_argument("--output", default="timings.csv")
    args = parser.parse_args()
    clients = [HTTPConnection("127.0.0.1", p, timeout=35) for p in args.ports]
    with open(args.output, "w", newline="") as output:
        rows = csv.writer(output)
        rows.writerow(["lng", "lat", "distance_m", "round", "port", "http_ms", "internal_ms", "point_count"])
        for distance in args.distances:
            payload = dict(lng=args.origin[0], lat=args.origin[1], distance_m=distance, angle_deg=5)
            body = json.dumps(payload)
            times = {c.port: [] for c in clients}
            expected = None
            geometry = None
            for r in range(-args.warmup, args.rounds):
                # Rotate the first server on every round to limit order bias.
                start = r % len(clients)
                for c in clients[start:] + clients[:start]:
                    result, ms, server_ms = query(c, body)
                    if args.baseline_port is not None:
                        exact = [f for f in result["features"] if f["properties"]["kind"] != "samples"]
                        if geometry is None:
                            geometry = exact
                        elif geometry != exact:
                            raise ValueError(f"geometry mismatch at {distance} m on port {c.port}, round {r}")
                    if c.port == args.baseline_port:
                        pass  # The previous algorithm sampled different routes.
                    elif expected is None:
                        expected = result
                    elif result != expected:
                        raise ValueError(f"result mismatch at {distance} m on port {c.port}, round {r}")
                    if r >= 0:
                        times[c.port].append(ms)
                        rows.writerow([*args.origin, distance, r+1, c.port, round(ms, 3), server_ms,
                                       result["metadata"]["point_count"]])
            output.flush()
            for port, samples in times.items():
                p95 = sorted(samples)[math.ceil(0.95 * len(samples)) - 1]
                print(f"{distance:5d}m :{port}  n={len(samples)}  median={median(samples):.2f}ms  p95={p95:.2f}ms",
                      flush=True)


if __name__ == "__main__":
    main()
