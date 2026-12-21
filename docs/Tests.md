# 虚空终端 1.4.2　合成回归与复现

2026 年 12 月 21 日 · Linux x86_64 · Go 1.24.4 · Node 24.24.0 · Python 3.12.16 · Playwright 1.62.0 · Chromium Headless Shell 151.0.7922.34 · WPE WebKit 26.5

阅读[本轮验收和限制](Verification142.md)。[1.4.1 历史结果](Tests141.md)独立保留，历史命令应使用相应版本的源码。本轮没有调用公开论文脚本、访问真实账号或用户论文库。全套阅读用例使用临时目录和合成数据，网络流程由本地传输层或浏览器拦截模拟。测试工具独立安装，不随应用分发。

## 实测范围

| 入口 | 结果 |
|---|---|
| `tests/scroll142.py` | 两内核各 180 个排版实例。旧版、仅修改行内 overflow 的对照组、新版均测量。原版 Chromium 有 109 个、WebKit 有 110 个可移动短式。后两组均为 0。WebKit 原版也没有常驻滚动槽 |
| `tests/inline142.py` | 两内核从应用界面到本地 HTML 再打开。两篇合成材料，7 个新版场景 × 3 类超宽式，逐一检查焦点、实际滚动量、首尾字符和上下文。每内核 3 处另发方向键。单篇与多篇 HTML 分别按 1280×850、412×800 视口核查。窄屏可读到表格第三列，文档无额外横向溢出。两份 HTML 无脚本、不附合成私人笔记或外部请求 |
| `tests/upgrade142.py` | 在旧服务写入隔离样例，1.4.2 各冷启两次。原件、笔记、七分支、候选历史与用户修订、物理页框、版本和有向边、原句高亮通过。已准备的磁盘文件字节、权限和修改时间保持一致。空凭据库是测试向量 |
| `tests/offline.py` | 两端旧套餐偏好启动、索引、导入、设置、拒绝、取消、手动再试、错误与中止授权模拟通过。未接触系统钥匙串 |
| `tests/e2e.py` | 每内核 10 个检查点，涉及七分支、原图、证据、导出、多篇 Markdown、备份、模拟权限和确认、32 页和 8 张合成图、诊断、停止等待、无自动重试及不完整结果不覆盖 |
| `tests/mathnodes.py` 和 `tests/diagnostics.py` | 每内核 15 个公式标签、命中区和独立 SVG 文本回退。合成 PDF 的页序、稀疏文字、图片、编码、摘录高亮 |
| Go、C、Node 和响应重放 | Go 竞态测试通过 55 个顶层测试、145 个子测试，零跳过。`go vet` 通过。C 模拟 7 种状态。5 个 Node 脚本和 8 种响应重放通过，覆盖公式与脚注、引文方向和歧义、模型建议、未完成事件及诊断 |
| 依赖与构建 | 233 个内置文件摘要一致。Go 模块列表仅含本项目。检查双架构、执行位、plist、ZIP 清单和临时签名代码页。没有做 Apple 验签、公证、真机运行或真实账户测试 |

上述数量是指定样例的检查点和元素数，不表示代码覆盖率、识别准确率或其他设备一定得到相同的像素数。

## 在源码根目录执行

先依照[准备测试环境](../tests/e2e.md)安装 Playwright 与浏览器。另需 Go 1.24 工具链、C 编译器、Node.js、Python 3.10 以上及 Bash。不要使用 `python -O`。以下命令在测试工具已准备好后运行，不要求登录或联网。若指定自备浏览器，可用 `AKASHA_CHROMIUM` 和 `AKASHA_WEBKIT`，诊断和节点测试可为当前内核单独设置 `AKASHA_TEST_BROWSER`。

```bash
set -e
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off PYTHONDONTWRITEBYTECODE=1
out=$(mktemp -d)
go test -race -count=1 -buildvcs=false ./...
go vet ./...
go list -m all
python3 licenses/verify-vendor.py
for script in tests/*.mjs; do node "$script"; done
bash tests/replay.sh
cc -Wall -Wextra -Werror tests/vault_policy.c -o "$out/policy"
"$out/policy"
python3 tests/scroll142.py --output "$out/probe"
for engine in chromium webkit; do
  python3 tests/inline142.py "$engine" --screenshots "$out/ui"
  python3 tests/mathnodes.py "$engine"
  python3 tests/diagnostics.py "$engine"
  python3 tests/offline.py "$engine"
  python3 tests/e2e.py "$engine"
done
```

## 可选的原版对照及合成库跨版复现

需要原始 `Akasha-Source-1.4.1.zip`，不需任何现有数据库或 PDF。以下脚本比较原始 ZIP 摘要。测试还会核验解压出的旧 UI 或旧源码目录摘要，目录有改动会退出。旧版滚动指标依赖内核与字体。如果环境没有复现原版可移动短式，对照探针会提示，仍可用上节命令单独测新版。

```bash
set -e
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off PYTHONDONTWRITEBYTECODE=1
old="$HOME/Downloads/Akasha-Source-1.4.1.zip"
echo "13b904407e0aa654d813aaa26ead1be4619b6d9cef20e4794234e5f5b117b2c7  $old" | shasum -a 256 -c -
work=$(mktemp -d)
unzip -q "$old" -d "$work/old"
base="$work/old/AkashaSource"
python3 tests/scroll142.py --baseline "$base" --output "$work/probe"
for engine in chromium webkit; do
  python3 tests/inline142.py "$engine" --baseline "$base" --screenshots "$work/ui"
  python3 tests/upgrade142.py "$engine" "$base"
done
```

## 构建与交付核验

Mac 构建方法见[说明](../README.md)。Linux 交叉构建用 Zig 0.14.1、Go 1.24.4、apple-codesign 0.29.0、Python 和 file。执行 `bash tools/cross/build.sh`。使用本地接口声明与链接桩，未携带 Apple SDK。静态核对不保证原生窗口能够启动。

将两份原始 ZIP 和清单放入同一目录，从解压出的源码目录运行 `python3 tools/verify_release.py "$HOME/Downloads"`，替换为实际目录。脚本只读检查清单中每个归档与条目的摘要、名称、字节、权限，ZIP 的 CRC、两个源码树内容、应用内清单和许可、版本及可执行文件架构。Mac 完整包内的 `bash verify-mac.sh` 可做本机只读检查。保留系统安全措施。摘要用于比较内容，不提供 Apple 身份认证。

## 本轮命令输出摘录

`MEASURE` 行的 `long` 标记为 A 行内、P 独立和 H 标题，每组依次记录类型、实移 CSS 像素、首字符可见、末字符可见。原版行的 `False` 是旧行为记录。新版这两项均须为 `True`。下列数据由本轮合成用例打印。


```text
chromium 151.0.7922.34 original movable=109/180 gutters=109/180
chromium 151.0.7922.34 only-visible movable=0/180 gutters=0/180
chromium 151.0.7922.34 current movable=0/180 gutters=0/180
webkit 26.5 original movable=110/180 gutters=0/180
webkit 26.5 only-visible movable=0/180 gutters=0/180
webkit 26.5 current movable=0/180 gutters=0/180
```

```text
TEST chromium 151.0.7922.34 1.4.1
MEASURE map-detail short 28 selfAuto 28 x/y overflow count 13 14 max px 2 4 wrapper or self range 15 movable 15 gutter 15 long [('A', 1101, True, True), ('P', 747, True, True), ('H', 0, True, False)]
MEASURE notes-and-proof short 28 selfAuto 28 x/y overflow count 13 15 max px 2 4 wrapper or self range 15 movable 15 gutter 15 long [('A', 972, True, True), ('P', 484, True, True), ('H', 0, True, False)]
MEASURE offline-map-detail short 28 selfAuto 28 x/y overflow count 10 15 max px 2 4 wrapper or self range 15 movable 15 gutter 15 long [('A', 984, True, True), ('P', 466, True, True), ('H', 0, True, False)]
MEASURE offline-narrow short 28 selfAuto 28 x/y overflow count 10 15 max px 2 4 wrapper or self range 15 movable 15 gutter 15 long [('A', 1407, True, True), ('P', 889, True, True), ('H', 0, True, False)]
MEASURE evidence-table short 27 selfAuto 27 x/y overflow count 13 15 max px 2 4 wrapper or self range 15 movable 15 gutter 15 long [('A', 1189, True, True), ('P', 828, True, True), ('H', 1051, True, True)]
PASS baseline measured synthetic, local-only, no account or model requests
TEST chromium 151.0.7922.34 current
MEASURE map-detail short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1110, True, True), ('P', 758, True, True), ('H', 1221, True, True)]
KEY map-detail ArrowRight moved the focused formula
MEASURE notes-and-proof short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 982, True, True), ('P', 495, True, True), ('H', 950, True, True)]
MEASURE offline-map-detail short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 994, True, True), ('P', 477, True, True), ('H', 962, True, True)]
KEY offline-map-detail ArrowRight moved the focused formula
MEASURE offline-narrow short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1417, True, True), ('P', 900, True, True), ('H', 1385, True, True)]
MEASURE evidence-table short 27 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1191, True, True), ('P', 831, True, True), ('H', 1053, True, True)]
MEASURE offline-evidence-table short 27 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1130, True, True), ('P', 778, True, True), ('H', 1060, True, True)]
KEY offline-evidence-table ArrowRight moved the focused formula
MEASURE offline-evidence-narrow short 27 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1374, True, True), ('P', 882, True, True), ('H', 1203, True, True)]
PASS inline regression synthetic, local-only, no account or model requests
```

```text
TEST chromium 151.0.7922.34 1.4.1 -> current
PASS 1.4.1 import, local reindex from synthetic index v1, edit, seven branches, note, edge
PASS cold start 1: notes, branches, formula history + anchor, directed edge + quote, library bytes/modes/mtimes including preferences and empty test vault, no account calls
PASS cold start 2: notes, branches, formula history + anchor, directed edge + quote, library bytes/modes/mtimes including preferences and empty test vault, no account calls
```

```text
TEST chromium 151.0.7922.34
PASS plan restarts, offline PDF reindex, notes, import, denial / cancellation, explicit retry, local-only status
PASS mock login failure and aborted login, no status retry or new submission
```

```text
TEST chromium 151.0.7922.34
PASS page marker saved and linked to original
PASS guide, PDF checks, rendering, proof links, folding, edits, manual Q&A and JSON
PASS six exports, original bytes, page validation, backup boundary
PASS evidence matrix, Markdown, citation vs. suggestion and back link
PASS restart, data persistence, duplicate and invalid PDF
PASS invalid map, discard, stale revision and explicit local apply
PASS mock denial, missing permission, login, cancel, approved scope, follow-up
PASS one-page text and JPEG review, preview, privacy, stop, discard, confirmed suggestion only
PASS 32 synthetic pages, eight images, safe errors, cancellation and no auto-retry
PASS TeX/TXT/MD import without submission, mock limit and logout, no off-origin requests
```

```text
TEST webkit 26.5 1.4.1
MEASURE map-detail short 28 selfAuto 28 x/y overflow count 13 15 max px 2 4 wrapper or self range 15 movable 15 gutter 0 long [('A', 1182, True, True), ('P', 722, True, True), ('H', 0, True, False)]
MEASURE notes-and-proof short 28 selfAuto 28 x/y overflow count 13 15 max px 2 4 wrapper or self range 15 movable 15 gutter 0 long [('A', 1038, True, True), ('P', 549, True, True), ('H', 0, True, False)]
MEASURE offline-map-detail short 28 selfAuto 28 x/y overflow count 10 15 max px 2 4 wrapper or self range 15 movable 15 gutter 0 long [('A', 1050, True, True), ('P', 531, True, True), ('H', 0, True, False)]
MEASURE offline-narrow short 28 selfAuto 28 x/y overflow count 10 15 max px 2 4 wrapper or self range 15 movable 15 gutter 0 long [('A', 1458, True, True), ('P', 939, True, True), ('H', 0, True, False)]
MEASURE evidence-table short 27 selfAuto 27 x/y overflow count 13 15 max px 2 3 wrapper or self range 15 movable 15 gutter 0 long [('A', 1195, True, True), ('P', 797, True, True), ('H', 1085, True, True)]
PASS baseline measured synthetic, local-only, no account or model requests
TEST webkit 26.5 current
MEASURE map-detail short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1191, True, True), ('P', 733, True, True), ('H', 1240, True, True)]
KEY map-detail ArrowRight moved the focused formula
MEASURE notes-and-proof short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1048, True, True), ('P', 560, True, True), ('H', 984, True, True)]
MEASURE offline-map-detail short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1060, True, True), ('P', 542, True, True), ('H', 996, True, True)]
KEY offline-map-detail ArrowRight moved the focused formula
MEASURE offline-narrow short 28 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1468, True, True), ('P', 950, True, True), ('H', 1404, True, True)]
MEASURE evidence-table short 27 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1203, True, True), ('P', 807, True, True), ('H', 1093, True, True)]
MEASURE offline-evidence-table short 27 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1226, True, True), ('P', 768, True, True), ('H', 1098, True, True)]
KEY offline-evidence-table ArrowRight moved the focused formula
MEASURE offline-evidence-narrow short 27 selfAuto 0 x/y overflow count 0 0 max px 0 0 wrapper or self range 0 movable 0 gutter 0 long [('A', 1364, True, True), ('P', 938, True, True), ('H', 1245, True, True)]
PASS inline regression synthetic, local-only, no account or model requests
```

```text
TEST webkit 26.5 1.4.1 -> current
PASS 1.4.1 import, local reindex from synthetic index v1, edit, seven branches, note, edge
PASS cold start 1: notes, branches, formula history + anchor, directed edge + quote, library bytes/modes/mtimes including preferences and empty test vault, no account calls
PASS cold start 2: notes, branches, formula history + anchor, directed edge + quote, library bytes/modes/mtimes including preferences and empty test vault, no account calls
```

```text
TEST webkit 26.5
PASS plan restarts, offline PDF reindex, notes, import, denial / cancellation, explicit retry, local-only status
PASS mock login failure and aborted login, no status retry or new submission
```

```text
TEST webkit 26.5
PASS page marker saved and linked to original
PASS guide, PDF checks, rendering, proof links, folding, edits, manual Q&A and JSON
PASS six exports, original bytes, page validation, backup boundary
PASS evidence matrix, Markdown, citation vs. suggestion and back link
PASS restart, data persistence, duplicate and invalid PDF
PASS invalid map, discard, stale revision and explicit local apply
PASS mock denial, missing permission, login, cancel, approved scope, follow-up
PASS one-page text and JPEG review, preview, privacy, stop, discard, confirmed suggestion only
PASS 32 synthetic pages, eight images, safe errors, cancellation and no auto-retry
PASS TeX/TXT/MD import without submission, mock limit and logout, no off-origin requests
```
