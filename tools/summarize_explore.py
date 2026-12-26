"""Check and tabulate the opt-in Go experiments. Python 3.9+, standard library."""
import csv
import itertools
from pathlib import Path
from statistics import median

ROOT = Path(__file__).resolve().parents[1] / "benchmarks"
SITES = {
    "beijing-haidian": "海淀", "beijing-huairou": "怀柔",
    "shanghai-xuhui": "徐汇", "shanghai-qingpu": "青浦",
    "shenzhen-luohu": "罗湖", "shenzhen-dapeng": "大鹏",
}
DISTANCES = (1000, 8000, 25000, 50000)
METHODS = ("bucket", "full", "shared", "radial", "dense16", "fifo50", "fifo300")
WORKERS = (1, 2, 4, 8)
ANGLES = (2, 5, 15)
POINTS = ("bucket", "dense16", "once", "thin300")


def load(name, dimensions):
    with (ROOT / name).open(encoding="utf-8", newline="") as file:
        rows = list(csv.DictReader(file))
    keys = set()
    for row in rows:
        key = tuple(row[field] for field in dimensions)
        if key in keys or None in row or None in row.values():
            raise ValueError(f"duplicate or malformed row {key}")
        keys.add(key)
        if median(float(row[f"run{i}_ms"]) for i in range(1, 6)) != float(row["median_ms"]):
            raise ValueError(f"wrong median {key}")
        if not (0 <= int(row["covered_300"]) <= int(row["ref_n"])):
            raise ValueError(f"wrong coverage {key}")
    expected = set(itertools.product(*(map(str, choices) for choices in dimensions.values())))
    if keys != expected:
        raise ValueError(f"{name} has {len(keys)} combinations, expected {len(expected)}")
    return rows


def select(rows, **criteria):
    return [r for r in rows if all(r[k] == str(v) for k, v in criteria.items())]


def total(rows, key):
    return sum(int(r[key]) for r in rows)


def rate(rows, num="covered_300", den="ref_n"):
    return f"{100 * total(rows, num) / total(rows, den):.2f}%" if total(rows, den) else "—"


def ms(rows):
    return f'{median(float(r["median_ms"]) for r in rows):.2f}'


def worst(rows, field):
    return f"{max(float(r[field]) for r in rows):.1f}"


def line(*cells):
    print("| " + " | ".join(map(str, cells)) + " |")


def table(title, *columns):
    print(f"\n## {title}\n")
    line(*columns)
    line("---", *(["---:"] * (len(columns) - 1)))


def main():
    rows = load("explore.csv", dict(site=SITES, distance_m=DISTANCES, algorithm=METHODS,
                                    workers=WORKERS, angle_deg=ANGLES))
    points = load("points.csv", dict(site=SITES, distance_m=DISTANCES, algorithm=POINTS))
    base = select(rows, workers=4, angle_deg=5)
    print("# 六个起点的骑行等距线实验汇总\n")
    print("见[实验方法与解读](explore.md)。时间单位为毫秒。每组取 5 次中位数，"
          "跨组再取中位数。覆盖率按参考点数加权，命中率按输出点数加权。")
    table("默认 5°、4 个工作协程", "算法", "输出数", "覆盖率", "命中率",
          "最远漏距 m", "最大偏离 m", *(f"{d//1000} km" for d in DISTANCES))
    for method in METHODS:
        group = select(base, algorithm=method)
        line(method, total(group, "out_n"), rate(group), rate(group, "near_300", "out_n"),
             worst(group, "max_miss_m"), worst(group, "max_off_m"),
             *(ms(select(group, distance_m=d)) for d in DISTANCES))

    table("逐点 A* 的 300 米覆盖率（4 个工作协程）", "起点", "目标角",
          *(f"{d//1000} km" for d in DISTANCES), "最高实际缺口 °")
    for site, label in SITES.items():
        for angle in ANGLES:
            group = select(rows, algorithm="radial", workers=4, site=site, angle_deg=angle)
            line(label, angle, *(rate(select(group, distance_m=d)) for d in DISTANCES),
                 worst(group, "boundary_gap_deg"))

    table("目标角与里程（4 个工作协程）", "目标角", "公里", "逐点覆盖率", "共享覆盖率",
          "逐点展开总数", "共享展开总数", "逐点 ms", "共享 ms", "分桶 ms")
    for angle, d in itertools.product(ANGLES, DISTANCES):
        group = select(rows, workers=4, angle_deg=angle, distance_m=d)
        radial, shared, bucket = (select(group, algorithm=m) for m in ("radial", "shared", "bucket"))
        line(angle, d//1000, rate(radial), rate(shared), total(radial, "visits"),
             total(shared, "visits"), ms(radial), ms(shared), ms(bucket))

    table("并行上限对照（5°）", "算法", "公里", *WORKERS, "1 对 8 加速比")
    for method, d in itertools.product(METHODS, DISTANCES):
        group = select(rows, algorithm=method, angle_deg=5, distance_m=d)
        times = [{r["site"]: float(r["median_ms"]) for r in select(group, workers=w)} for w in WORKERS]
        ratio = median(times[0][site] / times[-1][site] for site in SITES)
        line(method, d//1000, *(f"{median(t.values()):.2f}" for t in times), f"{ratio:.2f}×")

    table("分起点查看逐点 A* 并行波动（5°）", "起点", "公里", "1 协程 ms", "2 协程 ms",
          "4 协程 ms", "8 协程 ms", "1 对 8 加速比")
    for site, d in itertools.product(SITES, DISTANCES):
        group = select(rows, site=site, algorithm="radial", angle_deg=5, distance_m=d)
        times = [float(select(group, workers=w)[0]["median_ms"]) for w in WORKERS]
        line(SITES[site], d//1000, *(f"{v:.2f}" for v in times), f"{times[0]/times[-1]:.2f}×")

    table("独立的点集实验（4 个工作协程）", "算法", "输出数", "覆盖率", "最远漏距 m",
          "坐标字节合计", *(f"{d//1000} km" for d in DISTANCES))
    for method in POINTS:
        group = select(points, algorithm=method)
        line(method, total(group, "out_n"), rate(group), worst(group, "max_miss_m"),
             total(group, "coord_bytes"), *(ms(select(group, distance_m=d)) for d in DISTANCES))


if __name__ == "__main__":
    main()
