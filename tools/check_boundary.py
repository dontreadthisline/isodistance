"""Reference check for small queries. Expand every shape point as a graph vertex."""

import argparse
import heapq
import json
import math
from collections import defaultdict
from pathlib import Path
from urllib.request import Request, urlopen

import numpy as np


def distance(p, q):
    x, y = map(math.radians, p)
    u, v = map(math.radians, q)
    a = math.sin((v - y) / 2) ** 2 + math.cos(y) * math.cos(v) * math.sin((u - x) / 2) ** 2
    return 12742017.6 * math.asin(math.sqrt(a))


def reference(path, start, budget):
    def load(name):
        return np.load(path / (name + ".npy"), mmap_mode="r")

    lon, lat = start
    dy = (budget + 100) / 110000
    dx = dy / math.cos(math.radians(abs(lat) + dy))
    boxes = load("way_bbox")
    ways = np.flatnonzero(load("way_bike") & (boxes[:, 0] <= lon + dx)
                          & (boxes[:, 1] <= lat + dy) & (boxes[:, 2] >= lon - dx)
                          & (boxes[:, 3] >= lat - dy))
    ptr, lng, latitude, nodes = map(load, ["poly_ptr", "poly_lng", "poly_lat", "poly_node"])
    oneway, reverse, allowed = map(load, ["way_oneway_bike", "way_oneway_reverse", "node_bike"])
    edges = []
    positions = {"start": start}
    nearest = (math.inf, -1)
    for w in ways:
        indices = []
        for i in range(ptr[w], ptr[w + 1]):
            n = int(nodes[i])
            key = -i - 1 if n == 4294967295 else n
            positions[key] = float(lng[i]), float(latitude[i])
            indices.append(key)
        if reverse[w] and oneway[w]:
            indices.reverse()
        for a, b in zip(indices, indices[1:]):
            p, q = positions[a], positions[b]
            length = distance(p, q)
            # Locate the same snapped coordinate without relying on the Go CSR.
            if length:
                error = distance(p, start) + distance(start, q) - length
                nearest = min(nearest, (abs(error), len(edges)))
            edges.append((a, b, bool(oneway[w])))

    _, index = nearest
    a, b, one = edges.pop(index)
    edges.extend([(a, "start", one), ("start", b, one)])
    adjacency = defaultdict(list)
    for a, b, one in edges:
        length = distance(positions[a], positions[b])
        adjacency[a].append((b, length))
        if not one:
            adjacency[b].append((a, length))

    labels = {"start": 0.0}
    queue = [(0.0, "start")]
    while queue:
        cost, node = heapq.heappop(queue)
        if cost > labels[node]:
            continue
        if node != "start" and node >= 0 and not allowed[node]:
            continue
        for other, weight in adjacency[node]:
            d = cost + weight
            if d <= budget and d < labels.get(other, math.inf):
                labels[other] = d
                heapq.heappush(queue, (d, other))

    result = []
    for node, d in labels.items():
        if node != "start" and node >= 0 and not allowed[node]:
            continue
        for other, weight in adjacency[node]:
            remaining = budget - d
            if not 0 < remaining <= weight:
                continue
            # A blocked vertex may be approached from either side but
            # cannot be used as an entry into this segment.
            back = (other == "start" or other < 0 or allowed[other]) and any(
                n == node and length == weight for n, length in adjacency[other]
            )
            if back and labels.get(other, math.inf) + weight - remaining < budget - 1e-6:
                continue
            t = remaining / weight
            result.append(tuple(a + (b - a) * t for a, b in zip(positions[node], positions[other])))
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--data", type=Path, default=Path("../../data/osr-extract"))
    parser.add_argument("--url", default="http://127.0.0.1:8500/api/isodistance")
    parser.add_argument("--origin", type=float, nargs=2, default=[116.42, 39.93])
    parser.add_argument("--meters", type=int, default=3000)
    args = parser.parse_args()
    if not 1 <= args.meters <= 5000:
        parser.error("use 1–5000 m for the in-memory reference graph")
    body = dict(lng=args.origin[0], lat=args.origin[1], distance_m=args.meters)
    request = Request(args.url, json.dumps(body).encode(), {"Content-Type": "application/json"})
    with urlopen(request, timeout=35) as response:
        data = json.load(response)
    actual = [p for f in data["features"] if f["properties"]["kind"] == "boundary"
              for p in f["geometry"]["coordinates"]]
    expected = reference(args.data, data["metadata"]["snapped"], args.meters)
    if not expected or not actual:
        raise SystemExit("No points to compare. Pick a well-connected origin.")
    error = max(min(distance(p, q) for q in other)
                for points, other in ((actual, expected), (expected, actual)) for p in points)
    print(f"API {len(actual)} / reference {len(expected)}, symmetric maximum deviation {error:.4f} m")
    if error > 0.05:
        raise SystemExit("Boundary mismatch")


if __name__ == "__main__":
    main()
