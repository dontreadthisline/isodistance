# 路网等距分析 · isodistance

配送里程上限为 3 公里时，哪些道路可以送达？哪几条路只覆盖一部分？服务按道路通行方向计算最短里程，定位恰好达到上限的位置。[北京样本](https://dontreadthisline.github.io/isodistance/07-measure.html)展示了目标采样与逐边搜索的差异。

给定 WGS84 起点和 0–50,000 米的距离，返回沿 OpenStreetMap 骑行路网达到指定**最短路程**的位置，可选返回道路缓冲区。只依赖 Go 标准库。当前部署使用 Linux x86-64、Go 1.22+ 和 py-osr 格式 v1 的中国路网。

[阅读《路网等距分析》](https://dontreadthisline.github.io/isodistance/) · [四种算法推导](docs/bike-isodistance-algorithms.md) · [实验记录](benchmarks/README.md) · [路网抽取程序](https://github.com/dontreadthisline/py-osr)

## 运行

在仓库根目录执行。先用 `export OSR_DATA=...` 指定 py-osr 抽取目录，服务会以只读方式映射其中的数组。数据属于 © OpenStreetMap contributors，遵循 [ODbL](https://www.openstreetmap.org/copyright)。

```bash
go test ./...
: "${OSR_DATA:?请设置路网抽取目录}"
go test -count=1 -v ./...
CGO_ENABLED=0 go build -trimpath -o isodistance .
./isodistance -data "$OSR_DATA" -listen 127.0.0.1:8500
```

如果只有原始 PBF，把 `PBF` 设为源文件的绝对路径，`OSR_DATA` 设为新的绝对路径。在 py-osr 仓库执行 `uv run py-osr extract -i "$PBF" -o "$OSR_DATA" --shards 6` 生成数据。仅使用可信、同批次的 C 顺序、小端 NPY v1 数组。切换数据时重启进程，勿原地改写正在映射的文件。

## HTTP

本机访问 8500，map-platform 的 Vite 将同一路径转发至此服务。以下示例访问本机服务。

```bash
base=http://127.0.0.1:8500
curl -fsS "$base/api/isodistance/health"
curl -fsS "$base/api/isodistance" -H 'Content-Type: application/json' \
  -d '{"lng":116.42,"lat":39.93,"distance_m":3000,"angle_deg":5}'
```

`POST /api/isodistance` 必填 `lng`、`lat`、`distance_m`。可选 `angle_deg` 为 1–45 度，默认 5。响应是 GeoJSON FeatureCollection，坐标顺序为经度、纬度。用 `properties.kind` 区分下列要素。

| kind | 几何类型 | 含义 |
| --- | --- | --- |
| center | Point | 实际匹配的骑行起点 |
| boundary | MultiPoint | 本算法找到的等距点，按约 1 厘米坐标精度去重 |
| samples | MultiPoint | 按方位选出的真实等距点子集，北起顺时针 |
| area | Polygon | 可达道路经栅格缓冲后的示意面，可有空洞 |
| outline | LineString | 示意面的外圈，保留给 API 使用，地图默认隐藏 |

无对应几何时省略该要素。零米只返回起点和同位置的 boundary。连通分量内所有点均比目标近时，`point_count=0`，不会补画一个圆。起点到道路的距离 `metadata.snap_m` 单独报告，不计入路程。其他元数据含实际起点 `snapped`、等距点数 `point_count`、样本数 `sample_count`、最大角度缺口 `max_gap_deg`、覆盖标记 `coverage_complete`、栅格大小 `cell_m`、访问节点数和计算毫秒数。

错误返回 JSON 的 `error` 字段。400 表示参数错误，422 表示 250 米内无匹配道路，503 表示两个计算槽均忙，504 表示查询取消或超时。请求体上限 4 KiB，搜索超时 25 秒。

## 选择算法

HTTP 参数 `algorithm` 和地图上的计算方法一一对应。详见[实测表](benchmarks/README.md)和[六个起点的 300 米覆盖与并行度实验](benchmarks/explore.md)。

| 参数 | 计算方法 | 角度含义 |
| --- | --- | --- |
| `bucket` 默认 | 单源按距离分桶，返回全量等距点 | 仅控制可选的显示子集 |
| `full` | 单源启发式搜索并额外返回 area 和 outline | 仅控制可选的显示子集 |
| `radial` | 直线圆选目标，逐条 A* 规划并截断 | 首轮目标间隔和迭代停止阈值 |
| `shared` | 同一组圆周目标，所有轮共享增量最短路树 | 同上 |

### 逐轮向圆周目标规划

[实现代码](radial.go)从正北起，每隔 angle_deg 在半径为目标里程的球面圆上取一个目标。先串行生成目标并在 250 米内投影到骑行道路。radial 在本轮内将一条路线的 A* 搜索和截断作为一个独立任务，用到目标的球面距离作为启发值。shared 用一棵可继续扩展的 Dijkstra 树依次求解目标，收齐后只并行截断。两个版本都沿最短路保留跨越里程阈值的那段折线，按实际剩余距离插值。

每轮汇合后，按截点真实方位排序，对大于阈值的缺口在直线圆对应的中间方向补目标，包括跨正北的缺口。最多 8 轮。没有新增点、没有未尝试的中间方向或覆盖已满足时提前停止。`stop_reason` 分别为 no_progress、no_new_target、covered 或 round_limit。单条规划限长为目标距离的两倍加 500 米，避免孤岛拖慢请求。无匹配、不可达、超过上限或路线太短时跳过。两种方法可能遗漏支路，返回空集也不能断言没有可达点。`round_sizes` 记录各轮尝试的方向数。`visited_nodes` 对 radial 累加所有独立搜索的展开次数。若想计算全量点，使用 bucket 或 full。

### 全量路网搜索

1. 启动时将骑行道路的包围盒放入 0.05° 网格索引，查询时只检查与起点搜索框相交的网格。按道路包围盒筛选，在允许骑行的折线上投影起点。拆分命中的线段，按自行车通行标记、禁止通行节点、单行道及反向单行标记展开。
2. 从起点做一次[单源限距搜索](search.go)。bucket 使用 Dijkstra 顺序，按 16 米分桶，桶内用小顶堆保持浮点距离精度。它只计算道路截点，跳过栅格绘制。full 按 A* 的 `g + h` 排队。`g` 是沿道路已走的米数，`h = max(0, 目标米数 − 距起点的球面距离)` 是到理想直线圆的距离下界。它只控制处理顺序。弯路可能在圆内很远就已耗尽里程，所以只按 `g` 剪枝。为返回全部等距点和可达道路，仍需展开预算内的全部可达路口。这里没有对圆周上的每个点分别调用一次点到点 A*。
3. 共享每条最短路线到最后一个路口的前缀距离。把剩余路程不足以走完的末段放入候选列表，保留没有下一个路口的断头路。[选路](rounds.go)按角度顺序串行进行。初始每个角度区间选一条末端最接近该区间中线与直线圆交点的候选路线，空区间不造点。5° 时最多 72 条。
4. 同一轮的[截断](clip.go)按路线并行，沿末段的 OSM 折线逐段累计球面距离，在目标里程处插值。对双向道路还要检查另一端是否能更短地到达该点。例如长 100 米的边两端各距起点 30 米，预算 90 米时，这条边上最远位置也只有 80 米，两个候选截点都应去除。
5. 等所有任务结束，再按真实截点的方位找大于阈值的间隔，包括跨正北的缺口。在每个缺口中选择未处理路线继续截断。满足阈值、没有候选或达到 8 轮时停止。为保证 `boundary` 完整，对剩余路线单独执行最后一批截断，再从真实截点补空缺。无路可补时保留缺口，返回 `coverage_complete=false`。角度影响每轮选路和 `samples`，全量点和示意面保持一致。
6. 仅 full 将搜索走过且在预算内的道路栅格化，网格边长为 `max(1, distance_m / 256)` 米。扩张约三格后用 marching squares 追踪轮廓和孔洞。缓冲会覆盖部分水面、建筑或道路之间的空地，50 公里时每格约 195 米。地图上紫点表示等距位置，浅绿底表示道路缓冲区，可以关闭。

当前仅使用抽取文件内的通行标记，不处理路口转向限制关系、限时禁行、不同楼层或实时封路。最近道路可能属于孤立路段。地图现有路线规划使用时间成本，路线长度可能不同。结果供路网实验使用。

## 实测

2026-12-26 使用本地中国 OSM 抽取产物，包含 8,663,953 条 way 和 12,138,237 个路由节点。以下为全量截点数，随 OSM 数据和起点改变。

| 起点（经度、纬度） | 500 米 | 3 公里 | 50 公里 |
| --- | ---: | ---: | ---: |
| 北京 116.42, 39.93 | 7 | 181 | 1053 |
| 上海 121.48, 31.23 | 17 | 127 | 755 |
| 深圳 114.05, 22.54 | 22 | 166 | 306 |

[本地及 SUSE 性能报告](benchmarks/README.md)包含程序版本、CPU 分析、串并行对照和原始数据。首次启动会建立道路索引和弧长表。中国路网的有向邻接表与弧长额外占用约 702 MiB，进程内共享，原始数据保持只读。

## 查询并行度

除 radial 将单条路线规划与截断一起并行外，其他方案仅在每轮截断时启动并行任务。服务启动时单独[预计算](weights.go)完整道路弧长。启动参数 `-workers` 接受 1–16，默认取 4 和 `GOMAXPROCS` 中的较小值。已移除 `-sectors`。HTTP 同时接收的计算请求上限仍为 2，与单次查询的并行度无关。

响应的 `clip_workers` 是截断并行上限。全量模式中，`round_sizes` 是每轮派发的路线数（无任务时为 null），`remaining_routes` 是完成全量图层的最后一批任务数。候选会经过反向校验和去重，任务总数一般大于点数。

## 独立校验

[Python 参考实现](tools/check_boundary.py)依赖 NumPy，复用接口给出的吸附起点，在局部包围盒内逐点展开全部折线，用独立的邻接表和优先队列重算最短距离，再比较两个截点集合的双向最大最近邻距离。仅用于 1–5,000 米的小区域回归，不校验起点选择和示意面。

```bash
python3 tools/check_boundary.py --data "$OSR_DATA" \
  --url http://127.0.0.1:8500/api/isodistance --origin 116.42 39.93 --meters 3000
```

在上表三个起点及北京 (116.397, 39.909) 各查 500、3,000、5,000 米，12 组点数均相同，最大坐标差约 0.0073 米。两种实现共享同一份 OSM 数据，这一数字仅衡量计算结果的一致性。

## 构建设计之书

安装 Quarto 和 Python 3.9 或更高版本后，从仓库根目录运行 `./scripts/build-docs.sh`。用 `python3 -m http.server 8000 --bind 127.0.0.1 --directory docs-book/book` 预览。打开[落地页](http://127.0.0.1:8000/)后点击“读设计之书”进入序言。
