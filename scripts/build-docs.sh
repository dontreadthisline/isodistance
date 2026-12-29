#!/usr/bin/env bash
# build-docs.sh — isodistance 设计之书构建 (quarto + 本地 katex)
# 验证项: 搜索目标、页面数、零外网 CDN 引用
set -euo pipefail
cd "$(dirname "$0")/.."

QUARTO_BIN="${QUARTO_BIN:-quarto}"
if ! command -v "$QUARTO_BIN" >/dev/null 2>&1; then
  echo "错误: 未找到 quarto。安装: brew install quarto" >&2
  exit 1
fi

cd docs-book
"$QUARTO_BIN" render

# ---- 入口置换：落地页成为站点根，书首页改名 book.html ------------------------
# quarto preview / 静态部署的根路由是输出目录的 index.html——
# 置换后访问 / 即落地页，书从 book.html 进入。
mv book/index.html book/book.html
mv book/landing.html book/index.html
python3 - <<'PY'
import json
import re
from pathlib import Path
from urllib.parse import unquote

root = Path("book")
pages = {}
for path in root.glob("*.html"):
    html = path.read_text(encoding="utf-8")
    # 只改 Quarto 生成的链接。侧栏返回落地页的脚本仍指向 index.html。
    html = re.sub(r'href="(\./)?index\.html(?=["#])', r'href="\1book.html', html)
    path.write_text(html, encoding="utf-8")
    pages[path.name] = set(re.findall(r'\bid="([^"]+)"', html))

index = root / "search.json"
items = json.loads(index.read_text(encoding="utf-8"))
for item in items:
    for key in ("href", "objectID"):
        name, sep, fragment = item[key].partition("#")
        if name in ("index.html", "./index.html"):
            item[key] = "book.html" + sep + fragment
    name, _, fragment = item["href"].partition("#")
    name = name.removeprefix("./")
    if name not in pages or (fragment and unquote(fragment) not in pages[name]):
        raise SystemExit(f"无效的搜索目标: {item['href']}")

if not any(item["href"] == "book.html" for item in items):
    raise SystemExit("搜索索引缺少序言")
index.write_text(json.dumps(items, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(f"搜索索引: {len(items)} 条目标均有效 ✓")
PY

# ---- 产物验证 ---------------------------------------------------------------
# 注意: grep 无匹配返回 1，在 pipefail 下会静默杀掉脚本——必须 || true 兜住返回码
pages=$({ ls book/*.html 2>/dev/null || true; } | wc -l | tr -d ' ')
if [ "$pages" -lt 13 ]; then
  echo "错误: 预期至少 13 个页面（落地 + book 首页 + 11 章），实际 $pages" >&2
  exit 1
fi
echo "页面数: $pages ✓（入口置换完成：/ 即落地页）"

cdn=$({ grep -rlE 'https://cdn|https://unpkg|https://jsdelivr' book/*.html 2>/dev/null || true; } | wc -l | tr -d ' ')
if [ "$cdn" -ne 0 ]; then
  echo "错误: 发现 $cdn 个页面引用外网 CDN" >&2
  exit 1
fi
echo "零外网 CDN 引用 ✓"

for file in katex.min.js katex.min.css LICENSE.txt fonts/OFL.txt; do
  asset="resources/libs/katex/$file"
  if [ ! -s "$asset" ] || ! cmp -s "$asset" "book/$asset"; then
    echo "错误: 随书资源缺失或与源文件不符: $asset" >&2
    exit 1
  fi
done
echo "KaTeX 和许可声明随书打包 ✓"
echo "构建完成: docs-book/book/index.html"
