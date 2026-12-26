"""Time the four algorithms on an already running server."""
import json
import statistics
import sys
import time
import urllib.request

def query(url, algorithm, distance):
    body = json.dumps(dict(lng=116.42, lat=39.93, distance_m=distance,
                           angle_deg=5, algorithm=algorithm)).encode()
    request = urllib.request.Request(url + "/api/isodistance", body,
                                     {"Content-Type": "application/json"})
    start = time.perf_counter()
    with urllib.request.urlopen(request, timeout=35) as response:
        raw = response.read()
    ms = (time.perf_counter() - start) * 1000
    data = json.loads(raw)
    assert data["metadata"]["algorithm"] == algorithm
    points = next((f["geometry"]["coordinates"] for f in data["features"]
                   if f["properties"]["kind"] == "boundary"), [])
    return ms, points

def main(url):
    names = ["bucket", "full", "shared", "radial"]
    for distance in (3000, 10000, 50000):
        times = {k: [] for k in names}
        for r in range(4):
            points = {}
            for name in names[r:] + names[:r]:
                ms, points[name] = query(url, name, distance)
                if r:
                    times[name].append(round(ms, 3))
            assert points["bucket"] == points["full"]
        for name, values in times.items():
            print(distance, name, len(points[name]), statistics.median(values), values, flush=True)

if __name__ == "__main__":
    main(sys.argv[1].rstrip("/"))
