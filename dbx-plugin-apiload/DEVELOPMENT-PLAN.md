# API Load Test（com.zhjfs.apiload）开发计划

> 定位：DBX 插件版轻量接口压测——**粘贴 curl → 选负载 → 看实时曲线和结论**。
> 复杂度对标 Postman 内置性能测试（VU 模型 + 负载曲线 + 门禁），不碰专业档全家桶。
> 依据：本插件 skill（[.pi/skills/api-load-test/](.pi/skills/api-load-test/SKILL.md)——Postman 需求基线、
> 引擎契约与审查护栏）+ 仓库根 `.pi/skills/dbx-plugin-dev/` 全部规范。

## 一、v1 范围（做/不做）

**做**：
- curl 粘贴解析（前端），多请求场景（顺序执行）
- VU 模型 + 4 种负载曲线：`fixed` / `ramp-up` / `spike` / `peak`
- 实时指标流（RPS、p50/p95/p99、错误率，1Hz）
- 跑完：结论卡片（阈值绿/红判定）+ 延迟直方图 + 错误分类
- 历史记录（plugin storage，保留最近 20 次）+ 与上次基线对比

**不做**（明确出局）：
- ❌ MCP 贡献（agent 触发压测 = 审查敏感面，v2 再说）
- ❌ connection-provider（目标是粘贴的 URL，不是 DBX 连接）
- ❌ RPS 目标模型、分布式、非 HTTP 协议、HAR/Postman 导入、录制器
- ❌ 逐请求事件（永远 1Hz 聚合）

## 二、关键决策（已定，不再讨论）

| 决策点 | 结论 | 理由 |
|--------|------|------|
| 贡献点 | 纯 workbench | 无连接语义；ActiveMQ 插件已验证 workbench + `permissions:[]` 可过审 |
| curl 解析 | 前端 JS | 粘贴即解析零往返；sidecar 只收结构化 JSON |
| 负载引擎 | Go sidecar | k6/vegeta/hey 全是 Go；无 CORS/同源限制（native 进程不受浏览器约束） |
| 指标管道 | sidecar → `host.events` → `onHostEvent`，1Hz 聚合 | 事件 API 已核实；逐请求推送会打爆 UI |
| 图表 | 手写 canvas（零依赖单文件） | 沙箱 CSP 禁 CDN（skill 硬规则 5） |
| 历史 | `host.storage`（+ `capabilities.storage` 双探测），只存 run 摘要 | 单值 256KiB / 整库 1MiB 限额 |
| 容量预期 | 单机 1–3 万 RPS，UI 文案明示"非 wrk 级吞吐" | Postman 旧引擎才 500 VU，大众标准够用 |

## 三、架构与数据流

```
[UI] 粘贴 curl ──解析──▶ 场景表单(方法/URL/头/体/VU/时长/曲线/阈值)
  │  点击"开始"（确认弹窗：目标 + 量化影响 + 权限勾选）
  ▼ RPC: apiload/start {requests[], vu, durationSec, profile, thresholds}
[Go sidecar] VU worker 池 + 4 曲线调度 + keep-alive 连接池
  │  内存直方图/错误分类聚合
  ▼ host.events: kind="apiload.tick"，1Hz payload
[UI] onEvent(m) → 手写 canvas 实时曲线（RPS / p95 / 错误率）
  ▼ 结束事件
[UI] 结果页：结论卡片(阈值判定) + 直方图 + 错误分类 → storage 存摘要 → 基线对比
```

**RPC 契约（草案）**：
- `apiload/start`、`apiload/stop`、`apiload/status`
- 事件 payload：`{ elapsedSec, vu, sent, errors, rps, avgMs, p50, p95, p99, errBreakdown{} }`
- 结束事件附完整 summary（直方图桶 + TOP 慢样本摘要，供结果页渲染）

## 四、manifest 草案

```json
{
  "$schema": "https://raw.githubusercontent.com/t8y2/dbx/main/plugins/manifest.schema.json",
  "manifest_version": 1,
  "id": "com.zhjfs.apiload",
  "name": "API Load Test",
  "version": "0.1.0",
  "publisher": "zhjfs",
  "description": "Paste a curl command and stress-test the HTTP API: virtual users, load profiles, live metrics and pass/fail thresholds.",
  "icon": "assets/plugin.svg",
  "source": "https://github.com/ZHJ-FSLife/dbx-plugin/tree/main/dbx-plugin-apiload",
  "permissions": ["host.events", "host.storage"],
  "engines": { "dbx": ">=0.5.68", "host_api": "1" },
  "entrypoints": {
    "backend": { "executable": "bin/apiload" },
    "ui": { "root": "ui", "entry": "ui/index.html" }
  },
  "contributions": [
    { "type": "workbench", "id": "com.zhjfs.apiload.workbench",
      "label": "API Load Test", "icon": "assets/plugin.svg" }
  ],
  "localizations": {
    "zh-CN": { "name": "API 压测",
      "description": "粘贴 curl 命令即可对接口做压力测试：虚拟用户、负载曲线、实时指标与阈值判定。" }
  }
}
```

> 权限最小化核对（skill 第 2 步）：`host.events`（指标流）、`host.storage`（历史）。
> `host.workbench` 是否必需在第 2 步对照 manifest.md 核实——ActiveMQ 为 `[]` 且过审，倾向不加。

## 五、里程碑与验收

| 里程碑 | 内容 | 验收标准 | 估 |
|--------|------|----------|-----|
| **M0 前置** | 问维护者 monorepo 一仓多插件注册方式；workflow 加 `apiload-v*` tag 前缀与 `startsWith` 条件 | 维护者答复留档 | 0.5d |
| **M1 引擎** | Go sidecar：RPC、VU 调度、4 曲线、keep-alive 池、直方图、错误分类、stop | `go test`：4 曲线形状正确、直方图分位数误差 <5%、stop 后无泄漏 goroutine | 7–10d |
| **M2 UI 输入** | curl 解析器（`-X/-d/-H/-u/-k`、URL、引号转义）、场景表单、确认弹窗、start/stop | 贴 10 条真实 curl 全部解析正确；确认弹窗含目标+预估请求数+勾选 | 3–4d |
| **M3 实时+结果** | 1Hz 事件→canvas 曲线；结果卡片/直方图/错误分类；阈值判定；storage 历史+基线 | 断网/中途 stop 曲线不留残影；20 条历史裁剪正确；p95 对拍 `go test` 数据一致 | 5–6d |
| **M4 审查包** | 护栏终检 + 8 段披露预写 + `.dbx-store.json` + icon + README | 见第六节清单全绿 | 2d |
| **M5 发版** | sidecar 版本读 manifest（`version.go` 模式 + 单测）、CI workflow、打包、Release、商店 PR | `go test ./...` 过；5 平台构建绿；商店 PR 按官方模板 8 段 | 3–4d |

合计 **20–26 人日**。

## 六、审查护栏清单（#680 同款标准，M4 逐项过）

- [ ] 启动前二次确认：完整目标 URL + 量化影响（`100 VU × 60s ≈ 6 万请求`）+ 勾选"我有权压测该目标"
- [ ] 零默认/硬编码目标；示例 placeholder 不含可识别域名
- [ ] 跳过 TLS 校验（`-k`）为显式勾选项，**默认关**
- [ ] 无遥测、无子进程、sidecar 无监听端口
- [ ] 不存目标凭据明文（`-u` 密码仅内存）
- [ ] PR 披露预写：
  - *Permissions*: `host.events`（1Hz 聚合指标）、`host.storage`（最近 20 条 run 摘要），无连接权限
  - *Native sidecar*: Go 可执行文件，stdio JSONL，无监听端口/子进程，出站 HTTP 仅到用户粘贴并确认的目标
- [ ] UI 文案含"仅压测你有权测试的服务"

## 七、Monorepo 第二插件注意事项（AGENTS.md 硬约束）

1. **Tag 前缀**：`apiload-v0.1.0`（tag 是仓库级资源，与 activemq 的 `v*` 区分）
2. **workflow 触发条件**：`if: startsWith(tag, 'apiload-v')`（根 workflow 各自独立文件）
3. **`.dbx-store.json` icon 按仓库根拼路径**：`dbx-plugin-apiload/assets/...`
4. **`plugin-sources.json` 每仓只取最新一个含 `release-candidates.json` 的 Release**——两插件交替发版可能漏同步，**M0 必须先问维护者**（硬规则 7）
5. **发版前必查**：sidecar 自报版本 = `manifest.version`（复用 `backend/version.go` 读包内 manifest 模式 + 单测）
6. **LICENSE 已在仓库根**（Apache-2.0），无需重复
7. 本计划完成后同步 AGENTS.md 仓库地图加一行

## 八、v1.5 / v2 展望（不在本期）

- v1.5：AI 一句话报告（`host.ai`，用户显式点击）；被测机指标联动（ssh 插件 `ssh_metrics`）
- v2：MCP 工具（agent 触发，`write` 级 + 确认门禁）；connection-provider 化被测目标
