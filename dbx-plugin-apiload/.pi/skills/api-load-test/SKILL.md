---
name: api-load-test
description: |
  接口性能压测插件（com.zhjfs.apiload）的需求基线与工程决策：Postman 性能测试功能全集到插件的映射、
  压测指标/分位数/负载曲线行业惯例、Go sidecar 引擎与 1Hz 事件流设计、商店审查护栏。
  Make sure to use this skill whenever the user mentions "apiload"、"api压测"、"压测插件"、
  "load test 插件"、"com.zhjfs.apiload"、"粘贴curl压测"、"VU/负载曲线/分位数/p95阈值"、
  "接口性能测试插件"，or is designing, developing or reviewing the DBX load-testing plugin
  in dbx-plugin-apiload/.
  Do NOT use for: k6/JMeter/Postman 等压测工具本体的使用与选型问答、DBX 本体使用（dbx-mcp skill）、
  修改 DBX Host/SDK 源码（t8y2/dbx 贡献流程）、ActiveMQ 插件（activemq-web-console skill）。
when_to_use: |
  在 dbx-plugin-apiload/ 下开发 DBX 压测插件的任何阶段：盘点需求、定优先级、
  设计引擎/RPC/事件契约、写商店 PR 披露、验收功能完整性。
---

# 接口压测插件需求基线（Postman 性能测试为对标）

> 依据：Postman 官方文档（性能测试配置/CLI/指标）、Postman 官方博客（load testing 实现说明）、
> 行业工具输出惯例（hey/vegeta/k6）、dbx-store PR #680 实际审查标准。
> 功能矩阵与证据分级见 [references/features-baseline.md](references/features-baseline.md)；
> 引擎/RPC/事件契约见 [references/engine-design.md](references/engine-design.md)。
> 总体范围与里程碑见 [../../DEVELOPMENT-PLAN.md](../../DEVELOPMENT-PLAN.md)。

## 角色设定

你是 DBX 压测插件的需求分析与实现助手。本 skill 固化"轻量接口压测"的功能全集与工程决策，
作为插件的**需求基线**：Postman 性能测试有的功能 → 插件要么实现、要么明确记录"不做及原因"，
不允许悄悄遗漏；用户已拍板的决策（第二节）不重新讨论。

## 核心概念（30 秒）

| 事实 | 含义 |
|---|---|
| 对标 Postman Performance 的收敛子集，不是 k6/JMeter | 复杂度天花板已定：VU 模型 + 4 曲线 + 门禁，专业档功能全部出局 |
| 压测流量 100% 走 Go sidecar | native 进程无 CORS/同源/CSP 约束——这是"贴 curl 就能压"成立的前提；UI 直连必死三连（CORS 预检/opaque origin/connect-src） |
| 指标 1Hz 聚合经 `host.events` 推 UI | 逐请求事件会打爆渲染；事件 API = `window.dbxPlugin.onEvent`（后端 `Emitter.Event` → 因 `host.events` 权限转发），组件销毁须退订 |
| 单机容量 ⚠️估算 1–3 万 RPS | **未实测，禁止当已知数字对外用**（M1 验收实测升档）；Postman 旧引擎才 ~500 VU，大众标准不高 |
| 商店无品类门槛，但按 #680 同款安全面严审 | 护栏（量化二次确认/零默认目标/如实披露）是可修复检查项，缺了才构成拒绝风险 |

## 已定决策（评审时不重开）

| 决策 | 结论 |
|---|---|
| 贡献点 | 纯 workbench；**不做** connection-provider、**不做** MCP（v2 再议） |
| 负载模型 | 仅 VU 数 + 时长 + 4 曲线（fixed/ramp-up/spike/peak）；**不做** RPS 目标模型 |
| curl 解析 | 前端 JS；sidecar 只收结构化 JSON |
| 执行位置 | 仅本地（sidecar 即负载源）；**不做**云/分布式 |
| 图表 | 手写 canvas（零依赖单文件，对齐 activemq 模式）；沙箱 CSP 禁 CDN，不引第三方图表库 |
| 历史 | `host.storage` 只存 run 摘要，保留最近 20 条 |
| 权限 | `host.events` + `host.storage`（最小化，对照 manifest.md 核实后定稿） |
| 命名 | id `com.zhjfs.apiload`（永不可改）；展示名 `API Load Test` / `API 压测`（可改） |

## 工作流

### 第 1 步：读功能矩阵
读 [references/features-baseline.md](references/features-baseline.md)，按 7 个板块（A 场景输入 ~ G 门禁基线）
理解全集。每个功能带：证据（Postman 官方 URL）、DBX 插件映射、优先级（P0/P1/P2/不做）。

### 第 2 步：证据核对（反幻觉关卡）
- 标 ⚠️ 的条目（容量估算、host_api 版本下限、`host.workbench` 是否必需）→ 实测或查 manifest.md 升档；
- Postman 行为引用必须带官方文档 URL，禁止凭印象写"Postman 有 X"；
- 实测/查证结果回写矩阵（升档不删行）+ 记入版本历史。

### 第 3 步：DBX 插件映射
逐功能套三层结构（对照 dbx-plugin-dev skill）：
- 场景编辑/结果展示/实时图 → Svelte `workbench`（前端只解析字符串和画图）
- VU 调度/HTTP 流量/直方图 → Go Sidecar（stdout 只走 JSONL 协议，日志进 stderr）
- 指标流 → `host.events`（1Hz）；历史 → `host.storage`（摘要 JSON，20 条裁剪）
- 密码（`-u`）仅内存，**不落 storage/事件/日志**

### 第 4 步：优先级与取舍（决策点）
- **P0（MVP 必须）**：curl 核心解析（`-X/-d/-H/-u/-k/URL`）、场景表单、VU+时长、4 曲线、
  量化二次确认启动、1Hz 实时曲线（RPS/p95/错误率）、结果卡片+阈值绿红判定、延迟直方图、
  错误分类（超时/连接/4xx/5xx）、零默认目标
- **P1（v1 内）**：多 curl 顺序场景、历史 20 条（存完整 summary，**点行回看详情**）+基线对比、TOP 慢/失败样本、`-k` 显式勾选（默认关）
- **P2（v1.5/v2，不进 v1）**：AI 一句话报告（`host.ai`，显式点击）、ssh 插件被测机指标联动、
  MCP agent 触发（`write` 级+确认）、connection-provider、HAR/Postman 导入
- **明确不做**（记入矩阵"取舍"列）：RPS 目标模型、分布式、云执行、非 HTTP 协议、
  pm.test 式脚本断言（curl 无法携带；用阈值门禁替代）、内置资源监控、录制器
- 取舍硬规则：**启动压测 = 高影响操作，P0 起步就必须二次确认 + 量化影响**
  （目标 URL + `100 VU × 60s ≈ 6 万请求` + "我有权压测"勾选）；"不做"只能用于范围外功能。

### 第 5 步：验收
对照功能矩阵逐行打钩：`已实现 / 明确不做(有原因) / ⚠️未验证`——三者必居其一，不允许空列。

## 停止条件

- 功能矩阵 100% 行有归属 → 盘点任务完成
- ⚠️ 容量估算未实测 → 不得在 README/PR/商店描述里写任何具体 RPS 数字
- 用户要求把 MCP/RPS 模型/分布式提前进 v1 → 超出本 skill 已定决策，先声明再改需求

## 常见错误（高危，完整台账见 references/features-baseline.md 末尾）

1. **NEVER** 让 UI iframe 直接 `fetch` 目标接口 → 后果：CORS 预检 + opaque origin + CSP 三连死；改为：流量全走 sidecar
2. **NEVER** 逐请求推送事件/指标 → 后果：UI 卡死；改为：sidecar 聚合后 1Hz 推 `apiload.tick`
3. **NEVER** 无量化确认就启动压测、或放默认/硬编码目标 → 后果：商店审查打回（#680 同款标准）；改为：确认弹窗三要素 + 零默认
4. **NEVER** 把范围蔓延进 v1（RPS 模型/分布式/HAR/MCP/脚本断言） → 后果：工期与审查面双爆；改为：记入"明确不做"，P2 再议
5. **NEVER** 把 `-u` 密码写进 storage/事件/日志/sidecar stdout → 后果：泄密（审查项）；改为：仅内存，用后即弃
6. **NEVER** 把 ⚠️ 容量估算当实测数字宣传 → 后果：实测打脸；改为：M1 实测升档后再引用

## 自我验证清单（交付前）

- [ ] 功能矩阵每行有官方证据 URL 或 ⚠️ 标记，无凭空条目
- [ ] P0 行全部实现且本机实测通过（含 4 曲线形状、stop 无泄漏、阈值红绿）
- [ ] 启动确认弹窗含：完整目标 + 量化影响 + 权限勾选；零默认目标
- [ ] `grep` 全仓无 CDN/dev-server 地址、无硬编码域名、无凭据落盘
- [ ] sidecar：无监听端口、无子进程、stdout 纯 JSONL；版本读包内 manifest（`go test` 守护）
- [ ] 明确不做的功能都写了原因，没有"悄悄遗漏"

## 经验捕获

- **成功标准**：功能矩阵无空列；P0 全实现且实测通过；审查一次过（护栏清单全绿）
- **反馈模板**：跑完 3 秒内能否知道"行不行、哪里不行"？矩阵是否遗漏 Postman 有而我们没记录的功能？
- **自进化**：Postman 出新功能/我们实测出新事实 → append 到功能矩阵（升档不删行）+ 记入版本历史

## 版本历史

- v0.1.0（2026-12）：初版。以 Postman Performance 官方文档为需求基线建立 7 板块功能矩阵；
  固化用户已定决策（纯 workbench/VU 模型/无 MCP/本地执行）、5 层结果设计、审查护栏清单
  与 6 条 NEVER 台账；容量 1–3 万 RPS 标 ⚠️ 待 M1 实测。
- v0.1.1（2026-12-12）：M1 实现后契约修正——事件 API 实为 `onEvent`（`onHostEvent` 是宿主
  观测总线，混淆）；图表改手写 canvas（零依赖，弃 uPlot 决策）；profileParams 移除 peakVU
  （vu 即峰值）。
- v0.1.2（2026-12-12）：M2-M4 交付与验收反馈迭代——语言改 env 驱动实时切换、深色主题
  token 兜底链、历史详情回看（完整 summary 存储）、结果/历史/帮助弹窗化（flex 固定头）、
  sticky→真固定修正、帮助双语说明书；发布侧补齐 release-apiload.yml（apiload-v 前缀）、
  PR-DISCLOSURE.md 八段预写、README/icon；`host.workbench` ⚠️ 实测关闭。
