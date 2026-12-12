# 引擎与契约附录（DBX 压测插件 Sidecar 设计依据）

> 证据档位：`决策`（已拍板）/ `惯例`（行业成熟做法）/ `⚠️估算`（待 M1 实测升档）。
> 核心结论：**Go sidecar 即负载源**——native 进程不受 CORS/同源/CSP 约束，
> 这是"贴 curl 就能压"成立的前提；UI 只做字符串解析与画图。

## 1. 架构数据流（决策）

```
[UI] 粘贴 curl ──前端解析──▶ 场景表单(方法/URL/头/体/VU/时长/曲线/阈值)
  │  点击"开始" → 量化确认弹窗（目标 + 预估请求量 + 权限勾选，见 features-baseline G1）
  ▼ RPC (JSONL over stdio): apiload/start
[Go sidecar] VU worker 池 + 4 曲线调度 + keep-alive 连接池
  │  内存直方图 + 错误分类聚合（绝不逐请求上报）
  ▼ host.events: kind="apiload.tick"，1Hz
[UI] onEvent(m) → 手写 canvas 实时曲线（RPS / p95 / 错误率）
  ▼ kind="apiload.finished"（附完整 summary）
[UI] 结果页（卡片/直方图/错误分类）→ host.storage 存摘要 → 基线对比
```

分层红线：
- **UI 零出站**（M001）：iframe 不 `fetch` 任何目标地址
- **sidecar stdout 纯 JSONL**：日志一律 stderr（dbx-plugin-dev 硬规则 8）
- **事件退订**：组件销毁调用 `onEvent` 返回的取消订阅函数（host-api.md 惯例）；
  注意 `onEvent` 也会收到 env 消息，按 `m.method === "apiload.tick"` 过滤

## 2. RPC 与事件契约（草案，M1 定稿）

### `apiload/start`（UI → sidecar）

```jsonc
{
  "requests": [                       // 顺序场景，P0 可先只放 1 条
    {
      "method": "POST",
      "url": "https://api.example.com/orders",
      "headers": { "Content-Type": "application/json" },
      "body": "{\"sku\":\"A1\"}",     // 原始字符串，sidecar 不解析
      "insecure": false               // 对应 -k，来自显式勾选
    }
  ],
  "vu": 100,
  "durationSec": 60,
  "profile": "ramp-up",               // fixed | ramp-up | spike | peak
  "profileParams": { "baseVU": 10, "segments": [10, 40, 10] },  // vu 即峰值，无 peakVU 字段
  "thresholds": { "p95Ms": 200, "errorRatePct": 1 }
}
```

- 密码（`-u` 解出）只进本消息内存字段，**不落任何持久层/事件**（M005）
- 返回：`{ "runId": "...", "accepted": true }` 或错误（目标为空/参数越界直接拒绝）

### `apiload/stop`（UI → sidecar）→ 立即收缩 VU 并出 summary
### `apiload/status`（UI → sidecar，重连恢复用）→ 当前 tick 快照

### 事件 `apiload.tick`（sidecar → host → UI，1Hz）

```jsonc
{
  "kind": "apiload.tick",
  "payload": {
    "runId": "...", "elapsedSec": 12, "vu": 40,
    "sent": 51230, "errors": 12,
    "rps": 4270, "avgMs": 21.3,
    "p50": 18, "p95": 63, "p99": 140,
    "errBreakdown": { "timeout": 2, "connect": 0, "4xx": 8, "5xx": 2 }
  }
}
```

### 事件 `apiload.finished`

附完整 summary：分位数全集、直方图桶数组、状态码分布、TOP 慢/失败样本摘要（截断体长 ≤4KB）。
UI 收到后渲染结果页并写 storage。

## 3. 负载曲线定义（4 种，对标 Postman `--load-profile`）

| 曲线 | VU(t) 形状 | segments 语义 |
|------|-----------|---------------|
| `fixed` | 恒定 = vu | 无 |
| `ramp-up` | base → vu 线性爬坡，末段保持 | `[爬坡时长, 保持时长]`（空 = 全程爬坡） |
| `spike` | base →（短爬坡）vu →（短保持）→ base，之后保持 base | `[爬坡, 峰值, 回落]`（默认 ≈ `[dur/10, dur/20, dur/10]`） |
| `peak` | base → vu → 保持 → base（梯形，铺满全程） | `[爬坡, 峰值保持, 回落]`（默认 ≈ 四分法 `[dur/4, dur/2, dur/4]`） |

实现要点（`惯例`）：
- 控制循环 ticker（如 200ms）算出目标 VU 数，worker 池按需增减（只增不减再优雅回收空闲 worker）
- 调度用 Go monotonic 时钟（`time.Since` 基于单调时钟，Windows 无坑）
- 结束条件：duration 到 或 stop 请求；stop 后 worker 排空在途请求再出 summary

## 4. 指标计算（`惯例`，验收误差 ≤5%）

- **直方图**：对数分桶（如 1ms 起 ×1.2 倍增至 60s），每请求 O(1) 落桶；分位数 = 桶内线性插值
- **RPS**：窗口滑动（1s 窗）或累计 sent/elapsed，tick 时取窗口值更贴曲线
- **错误分类**：`net.Error.Timeout()` → timeout；`ErrConnectionRefused/reset` → connect；状态码 4xx/5xx 分列；**不把 4xx 全算失败**——默认 4xx 计"客户端错误"进错误率，可后续加白名单（记 P2）
- **TOP 样本**：固定容量小顶堆（如 TOP 10），只存 时间点/耗时/状态码/URL/体前 512B

## 5. HTTP 客户端调优（`惯例`）

```go
&http.Transport{
  MaxIdleConns:        maxVU * 2,
  MaxIdleConnsPerHost: maxVU,          // 每 VU 一条 keep-alive 连接
  IdleConnTimeout:     30 * time.Second,
  DisableCompression:  false,          // 保持默认，字节统计才真实
}
&http.Client{ Timeout: perRequestTimeout, CheckRedirect: limit(10) }
```

- 每 VU 一个 goroutine + 独立 `http.Request`（body 用 `bytes.NewReader` 每次重建）
- Dial 超时/DNS 超时显式设置，避免单目标慢拖死 worker 池
- **连接数上限 = maxVU**，UI 在 start 前用 `vu` 校验提示（Windows 默认动态端口范围 ~1.6 万，留余量）

## 6. curl 解析规范（前端，P0 范围）

| 支持 | 语法 |
|------|------|
| ✅ | `curl 'URL'`、`-X METHOD`、`-d/--data/--data-raw`（推断 POST + JSON 头）、`-H`、`-u user:pass`、`-k`、`-b cookie`、`--url`、多个 `-d/-H` 累加、`\<` 换行续行、单双引号与 `\"` 转义 |
| ⚠️ 降级提示 | `-F/--form`（multipart，v1 提示不支持）、`--data-urlencode`（提示按原样手改） |
| ❌ 不支持 | `--config`、`-z`、SSH 隧道类、脚本文件引用 → 解析失败必须**明确报错并标出行号**，禁止静默丢参数 |

解析产物 = §2 的 `requests[]`；解析在前端（零往返），sidecar 不碰 curl 语义。

## 7. 历史存储 schema（`决策`）

```jsonc
// host.storage key: "runs"（单值 JSON 数组；条数≤20 且序列化≤180KB，超出丢最旧）
{
  "ts": 1733600000,
  "target": "https://api.example.com/orders",   // 展示用；剥 query/userinfo，不含凭据
  "summary": { /* 完整 finishSummary：thresholds/histogram/topSlow/topFail/statusCounts… */ }
}
```

- 单条完整 summary ≈ 8–10KB（直方图桶 + TOP 样本含响应体截断）；`trimSummary` 先把
  `bodyExcerpt` 截到 256B，仍 >12KB 则去 excerpt、TOP 慢砍到 5 条
- 预算：整体序列化 ≤180KB（单值 256KiB 限额留余量），超预算从最旧丢——
  **按体积裁剪，不只按条数**（旧扁平摘要条目兼容读取，无详情可点）
- 历史行点击 → 用存储的 summary 重跑 `renderResults` 全管线（与 finished 事件同一条
  渲染路径），带"正在查看历史详情"徽标，运行中禁止切换
- 基线对比 = 最近一条 `thresholds.pass` 的条目（回看历史时排除自身）

## 8. 容量与版本

- **实测（2026-12-12，Windows x64 + Go 1.23，`TestCapacitySmoke`）**：VU=200、3s、1KiB 响应、
  回环目标 → **平均 88,384 RPS**（266,669 请求，p50=1.5ms、p95=5.9ms、0 错误）。
  引擎上限远高于实际场景需要——真实目标受网络延迟约束（RPS ≈ VU/延迟，如 100 VU×50ms ≈ 2,000 RPS），
  引擎不会成为瓶颈；引用数字必须注明"本机回环实测"，跨机/公网会低得多。
  - 原 ⚠️ 估算 1–3 万 RPS：**升档为实测**（回环上界）；测试是测量非门槛，`-short` 跳过
- 事件带宽：1Hz × ~300B ≈ 可忽略；若 P1 加直方图预览可 2Hz 封顶
- Sidecar 版本：复用 Activemq `backend/version.go` 模式（启动读包内 manifest.json）+ 单测守护，
  避免 v0.1.1 拒载事故重演（dbx-plugin-dev skill「发版前必查」）
- `host.workbench` 权限：**已实测不需要**——manifest 仅 `host.events`+`host.storage`，
  工作台在 DBX 客户端与开发宿主均正常渲染（2026-12-12 用户验收），与 Activemq 先例一致，⚠️ 关闭

## 版本历史

- v0.1.0（2026-12）：初版。架构分层红线、RPC/事件契约草案、4 曲线定义、直方图分桶与
  HTTP 调优惯例、curl 解析支持矩阵、storage schema、⚠️容量估算（待 M1 实测）。
- v0.1.1（2026-12-12）：M1 实现后修正——事件 API 改 `onEvent`（原 onHostEvent 为宿主观测
  总线，误用）；profileParams 移除 peakVU（vu 即峰值）；spike/peak 默认分段定稿；
  容量升档：回环实测 88,384 RPS（TestCapacitySmoke）。
- v0.1.2（2026-12-12）：历史存储改存完整 summary（点行回看详情），原纯摘要方案取消；
  trimSummary + 180KB 体积预算按量裁剪；基线回看排除自身。
- v0.1.3（2026-12-12）：M4 收尾——`host.workbench` ⚠️ 升档为实测不需要；
  发布 workflow（`apiload-v` 前缀）、PR 披露预写（PR-DISCLOSURE.md）、README/icon 定稿。
