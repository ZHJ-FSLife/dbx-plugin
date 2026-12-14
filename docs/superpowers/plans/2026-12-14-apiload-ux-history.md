# apiload UX + 历史增强 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** apiload 插件 4 项增强：开始压测前自动解析 curl、解析器容忍未定义参数、三个运行图表入历史、历史可复制当时的 curl；完成后打 windows-x64 本地包。

**Architecture:** 全部改动在前端单文件 `dbx-plugin-apiload/ui/index.html`（后端零改动，`go test ./...` 保持绿）。历史条目新增 `series`（降采样的三条时序）与 `curl`（原文或由 scenario 重建）两个字段；查看历史详情时用存的 `series` 重绘三张折线图。

**Tech Stack:** 原生 JS（单文件 HTML，无构建）、canvas 折线图 `drawLine`、host.storage（256KiB 单值上限）、`dbx-plugin package .`（CLI 0.1.11 已装）。

**Spec:** 本计划即 spec（用户 4 点需求，见 Goal）。

## Global Constraints

- 分支：一切提交在 `feat/apiload-ux`，不合 main（AGENTS.md 分支流程）
- 提交信息前缀：`feat:` / `fix:` / `docs:`，正文说明根因
- 后端不动：`GOWORK=<apiload>/.dbx-dev/go.work go test ./...`（在 backend/ 下运行）必须保持通过
- 历史存储：单值 ≤256KiB，现有总预算 `HISTORY_BUDGET = 180000` 字节不改；条目裁剪阈值 12000 字节不改（series 必须先降采样塞进去）
- i18n：所有新增 UI 文案必须 zh-CN + en 两套（`lang` 切换靠 `t()`）
- 无 JS 测试框架：验证 = 提取 `<script>` 内容过 `node --check` + `dbx-plugin dev` 手工冒烟 + 后端 `go test`
- 打包：`cd dbx-plugin-apiload && dbx-plugin package .`（本机 windows-x64），产物进已 ignore 的 `dist/`；manifest version 默认保持 `0.1.0`（仅本地看效果，不发版）

## Review Focus

1. **自动解析覆盖"从没点过解析"**：textarea 有内容但 `lastParsedInput` 为空 → start 必须触发 parseAll，而不是拿着空 scenario 报"场景里没有请求"。测试 = Task 1 Step 3 的手工冒烟用例 1。
2. **自动解析不能吞掉手工编辑的 scenario**：用户解析后手工点了 chip 的 ×，textarea 未变 → start 不得重新解析把删掉的请求加回来。测试 = Task 1 Step 3 手工用例 2（`lastParsedInput` 只在 textarea 内容变化时才重解析）。
3. **解析失败时 start 必须中止**：textarea 改坏后点 start → 不得用上一次的旧 scenario 静默开跑，错误要显示在 parseError/runHint。测试 = Task 1 Step 3 手工用例 3。
4. **未知 flag 的"带值参数"**：如 `--resolve host:port:addr`，flag 被忽略后其值是裸 token——不得报错、不得被当成 URL（url 已有值时忽略 + warning）。测试 = Task 2 Step 2 的 node 断言脚本用例。
5. **历史时序不撑爆存储**：3600s 的 run 有 3600 tick ×3 条序列，直接存会击穿 180KB 预算导致历史只剩 1-2 条。降采样上限 200 点/条，写入前检查。测试 = Task 3 Step 2 的 node 断言脚本（对 3600 点输入断言输出 ≤200 且首尾保留）。

---

### Task 1: 开始压测前自动解析 curl

**Files:**
- Modify: `dbx-plugin-apiload/ui/index.html`（`parseAll` 约 L575、`startBtn` listener 约 L702）

**Interfaces:**
- Produces: 模块级 `let lastParsedInput = ""`；`parseAll()` 成功时置 `lastParsedInput = $("curl").value.trim()`，失败（errors.length）时不更新
- Consumes: 现有 `parseAll()`（同步，错误写入 `#parseError`）、`collectParams()`、`openConfirm()`

- [ ] **Step 1: 实现**

a) 声明 `let lastParsedInput = "";`（与 `let requests = []` 同处）。
b) `parseAll()` 成功分支（`requests = parsed; renderChips();` 处）前加 `lastParsedInput = $("curl").value.trim();`；`errors.length` 提前 return 分支不更新。
c) `startBtn` click handler 首行改为：

```js
const raw = $("curl").value.trim();
if (raw && raw !== lastParsedInput) parseAll();
```

之后照旧 `collectParams()`。parseAll 失败时 `requests` 保持旧值、`#parseError` 显示红字——若旧 scenario 也为空，`collectParams` 抛 `noRequests`，由现有 `showRunError` 显示。

- [ ] **Step 2: 语法校验**

Run: 提取 script 过 node --check（见 Task 5 Step 1 的命令）
Expected: 无输出（通过）

- [ ] **Step 3: 手工冒烟**（`cd dbx-plugin-apiload && dbx-plugin dev --path . --port 5190`）

1. 粘贴 curl **不点解析** → 直接点开始 → 确认弹窗目标正确、能开跑
2. 解析后手工删掉一个 chip（textarea 不动）→ 开始 → 确认弹窗仍是删减后的 scenario（没有复活）
3. 把 textarea 改成 `curl -X` （坏命令）→ 开始 → 确认开跑被中止且 parseError 显示错误
4. 全部通过后 commit：`git add -A && git commit -m "feat: 开始压测前自动解析 curl，防止忘记点解析"`

---

### Task 2: 解析器容忍未定义参数

**Files:**
- Modify: `dbx-plugin-apiload/ui/index.html`（`parseCurlCommand` default 分支约 L541、`BOOL_FLAGS` L505、i18n `parseHint` L372）

**Interfaces:**
- Produces: 未知 flag/裸参数 → `warnings.push(...)` 而非 throw；`BOOL_FLAGS` 死常量删除
- Consumes: 现有 `warnings` 数组、`UNSUPPORTED_HINTS`（带值的已知不支持 flag 仍走"消费值 + 提示"）

- [ ] **Step 1: 写 node 断言脚本**（放 `%TEMP%\pi-agent\parse-check.js`）

提取 `<script>` 块（正则 `/<script>([\s\S]*)<\/script>/`），stub 掉顶层 DOM 访问后直接 `eval`，断言：
- `parseCurlCommand("curl -i -s https://a.com/x")` → 不抛，warnings 含 `-i`，request.url 正确
- `parseCurlCommand("curl --resolve a:443:1.2.3.4 https://a.com/")` → 不抛，url = `https://a.com/`（`--resolve` 忽略 + 其值当裸参数忽略，均有 warning）
- `parseCurlCommand("curl https://a.com/1 https://a.com/2")` → 不抛，url = 第一个，warning 含 extra argument
- `parseCurlCommand("curl -X POST -d a=1 https://a.com/")` → 行为不变（回归）

注：脚本需把 `parseCurlCommand`/`tokenize`/`splitCommands` 所在 script 段截取出来 eval（跳过事件绑定段）；若顶层 DOM 依赖导致无法整体 eval，退化为只截取从 `function tokenize` 到 `function parseAll` 之前的纯函数段。stub 需提供 `$`、`document`、`dbx` 空对象。

- [ ] **Step 2: 运行断言脚本确认现状 FAIL**

Run: `node "$TEMP/pi-agent/parse-check.js"`
Expected: `-i` 用例 FAIL（`unsupported flag: -i`）

- [ ] **Step 3: 实现**

a) `default:` 分支改为：

```js
default:
  if (tok.startsWith("-")) { warnings.push(tok + " ignored (unsupported flag)"); break; }
  if (url !== null) { warnings.push("extra argument ignored: " + tok); break; }
  url = tok;
```

b) 删除未使用的 `const BOOL_FLAGS = ...`（L505，全文件无引用）。
c) i18n `parseHint` 追加说明：zh `"…多条 curl 按顺序组成场景；未识别的参数自动忽略"`，en 对应 `"…; unrecognized flags are ignored"`。

- [ ] **Step 4: 运行断言脚本确认 PASS**

Run: `node "$TEMP/pi-agent/parse-check.js"`
Expected: 4 个用例全 PASS

- [ ] **Step 5: 语法校验 + commit**

```bash
# node --check 提取的 script
git add -A && git commit -m "feat: curl 解析器容忍未定义参数（-i 等），只警告不报错"
```

---

### Task 3: 三个运行图表写入历史并在详情中重绘

**Files:**
- Modify: `dbx-plugin-apiload/ui/index.html`（`saveRun` 约 L931、`renderResults` L780、`showHistoryDetail` L1002、i18n）

**Interfaces:**
- Produces:
  - `downsample(points, max=200) -> [{t,v}]`：均匀步长抽样，必保留首、尾点
  - 历史条目新增 `entry.series = {rps, p95, err}`（均经 downsample）
  - `renderResults(s, opts)` 新增 opts.series 语义（见 Step 1c）
- Consumes: 模块级 `live = {rps, p95, err}`（finish 后仍有效，`enterRunning` 才清）、现有 `drawLine(canvas, points, {color, threshold})`

- [ ] **Step 1: 实现**

a) 加 `downsample` 纯函数（放 `drawLine` 附近）：

```js
function downsample(points, max = 200) {
  if (points.length <= max) return points;
  const stride = Math.ceil(points.length / max);
  const out = points.filter((_, i) => i % stride === 0);
  if (out[out.length - 1] !== points[points.length - 1]) out.push(points[points.length - 1]);
  return out;
}
```

b) `saveRun(s)` 的 entry 增加：`series: { rps: downsample(live.rps), p95: downsample(live.p95), err: downsample(live.err) }`。放在 `trimSummary(s)` 之前组装，使 12000 裁剪阈值把 series 一起计入（降采样后约 +9KB，触发裁剪时 topFail 摘录先被剥掉，series 最后才考虑剥空——若单条仍 >12000，则把 series 各降到 50 点重试一次，仍超则丢弃 series 字段保历史可用）。
c) `renderResults(s, opts)` 在 `drawHistogram(...)` 之后统一重绘三图：

```js
const series = opts && opts.series ? opts.series
  : (opts && opts.fromHistory ? { rps: [], p95: [], err: [] } : live);
drawLine($("chartRps"), series.rps, { color: "#3b82f6" });
drawLine($("chartP95"), series.p95, { color: "#f59e0b", threshold: (s.thresholds && s.thresholds.p95MsGiven) || null });
drawLine($("chartErr"), series.err, { color: "#ef4444" });
```

语义：看历史 → 用 entry.series（legacy 条目无 series → 空图显示 "–"，不误导）；实时 finish/点 resultsBtn → 用内存里的 live（与 onTick 画的同一数据）。

d) `showHistoryDetail(index)` 改为 `renderResults(entry.summary, { fromHistory: entry.ts, series: entry.series })`。

- [ ] **Step 2: node 断言 downsample**（并入 Task 2 的 parse-check.js 或独立 `ds-check.js`）

断言：`downsample(3600点)` → 长度 ≤200 且 `out[0]===points[0]`、`out.at(-1)===points.at(-1)`；`downsample(10点)` → 原样返回同一引用。

Run: `node "$TEMP/pi-agent/ds-check.js"` → PASS

- [ ] **Step 3: 语法校验 + 后端回归 + commit**

```bash
cd dbx-plugin-apiload/backend && GOWORK="$(dirname "$(pwd)")/.dbx-dev/go.work" go test ./...   # ok
git add -A && git commit -m "feat: 吞吐/延迟/错误率三图随历史保存，详情页按时序重绘"
```

- [ ] **Step 4: 手工冒烟**

跑一次短压测（有波动的 target）→ 结束后开历史详情看**更早一条** → 三图应显示该条的曲线（非当前 run）；点 × 关掉再点"结果"按钮 → 三图回到最近一次 run 的曲线；开一条**旧格式**（升级前存的）历史 → 三图显示 "–"。

---

### Task 4: 历史记录复制当时的 curl

**Files:**
- Modify: `dbx-plugin-apiload/ui/index.html`（`cfOk` listener 约 L680、`saveRun` L931、`renderHistory` L958、i18n）

**Interfaces:**
- Produces:
  - `let lastCurlText = ""`——`cfOk` 点击（真正开跑）时置为 `$("curl").value.trim()`
  - `requestsToCurl(reqs) -> string`：由 scenario 重建（`curl -X M 'url'` + 每个 `-H 'K: V'` + `--data-raw 'body'` + `-k` 当 insecure；单请求不换行，多请求用 ` && \` 续行）
  - 历史条目新增 `entry.curl`（`lastCurlText || requestsToCurl(requests)`）
  - 历史表最后一列"⧉"复制按钮
- Consumes: 模块级 `requests`、`navigator.clipboard`（fallback `document.execCommand("copy")`）

- [ ] **Step 1: 实现**

a) `cfOk` handler 内（`dbx.invoke("apiload/start")` 之前）加 `lastCurlText = $("curl").value.trim();`
b) 加 `requestsToCurl` 纯函数（URL/头/值一律单引号包裹，值内单引号转义为 `'\''`）。
c) `saveRun` entry 加 `curl: lastCurlText || requestsToCurl(requests)`；`requestsToCurl` 抛错或结果为空时省略该字段。
d) `renderHistory` 表头加 `<th></th>`（title 用 i18n `copyCurl`），每行尾加单元格放按钮：

```js
const btn = document.createElement("button");
btn.className = "ghost"; btn.textContent = "⧉"; btn.title = t("copyCurl");
btn.addEventListener("click", (ev) => { ev.stopPropagation(); copyText(entry.curl); });
if (!entry.curl) btn.disabled = true;
```

`stopPropagation` 防止触发行的"点开详情"。
e) 加 `copyText(text)` helper：`navigator.clipboard.writeText` 失败/不可用时回退到隐藏 textarea + `document.execCommand("copy")`；成功后按钮短暂显示 `✓`（600ms 还原）。
f) i18n：`copyCurl: "复制 curl"` / `"Copy curl"`；`curlCopied: "已复制"` / `"Copied"`。

- [ ] **Step 2: 语法校验 + commit**

```bash
git add -A && git commit -m "feat: 历史记录支持复制当时的 curl 命令"
```

---

### Task 5: 全量验证 + 打 windows 包

**Files:**
- 无新增改动（只验证与打包）

- [ ] **Step 1: 提取 script 做语法校验**（每个 Task 的通用验证命令）

```bash
cd dbx-plugin-apiload && python -c "
import re, tempfile, subprocess, os, sys
html = open('ui/index.html', encoding='utf-8').read()
js = re.findall(r'<script>([\s\S]*?)</script>', html)
assert js, 'no script block'
p = os.path.join(tempfile.gettempdir(), 'pi-agent', 'apiload-syntax.js')
os.makedirs(os.path.dirname(p), exist_ok=True)
open(p, 'w', encoding='utf-8').write('\n'.join(js))
r = subprocess.run(['node', '--check', p], capture_output=True, text=True)
print(r.stderr or 'syntax OK'); sys.exit(r.returncode)"
```

Expected: `syntax OK`

- [ ] **Step 2: 后端回归**

Run: `cd dbx-plugin-apiload/backend && GOWORK="$(dirname "$(pwd)")/.dbx-dev/go.work" go test ./...`
Expected: `ok github.com/zhjfs/apiload`

- [ ] **Step 3: `dbx-plugin dev` 完整冒烟**

1. 不点解析直接开始（Task 1 用例 1-3）
2. 贴 `curl -i -X POST -d a=1 https://httpbin.org/status/500` 之类 → 解析出 warning 不报错；`-i` 被忽略（Task 2）
3. 跑一次 20-30s 有 4xx/5xx 的压测 → 结果三图有曲线 → 开历史详情 → 三图仍是当时的曲线 → 表尾 ⧉ 复制 → 粘贴出可再执行的 curl（Task 3/4）
4. 中途刷新页面 → `apiload/status` 恢复仍在跑 → 跑完历史照常（回归）

- [ ] **Step 4: 打 windows 包**

```bash
cd dbx-plugin-apiload && dbx-plugin package .
# → dist/com.zhjfs.apiload-0.1.0-windows-x64.dbxp + .artifact.json
```

Expected: 打包成功，`.artifact.json` 的 sha256 与文件一致（包内自带校验）。

- [ ] **Step 5: 汇报**

向用户给出：分支名 + 4 个 commit、`.dbxp` 绝对路径、安装后验证清单。**不合 main**（等用户确认效果）。
