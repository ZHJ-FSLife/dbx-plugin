# 功能基线矩阵（Postman Performance 对标 + 行业指标惯例）

> 证据档位：`官方`（Postman 文档/博客原文）/ `行业`（hey/vegeta/k6 等工具输出惯例）/
> `决策`（用户已拍板）/ `⚠️待验证`（估算或未查证，落地前必须实测）。
> 用法：插件每个功能 → 本矩阵要么有实现行、要么有"不做"行，**不允许空列**。

## 板块 A：场景输入

| # | 功能 | Postman 行为（证据） | DBX 插件映射 | 优先级 |
|---|------|---------------------|--------------|--------|
| A1 | Collection 即场景 | 用集合里的请求序列当压测场景，功能/性能测试一套两用（[配置文档](https://learning.postman.com/docs/tests-and-scripts/performance-testing/performance-test-configuration)） | **决策**：输入改为粘贴 curl（零门槛），解析在前端 | P0 |
| A2 | curl 粘贴导入 | Postman 全局支持 curl 导入（产品通用能力） | 前端解析 `-X/-d/-H/-u/-k/URL`，出请求表单可改 | P0 |
| A3 | 多请求顺序执行 | 每个 VU 串行跑完整集合序列（[官方博客](https://blog.postman.com/early-access-to-postman-api-performance-testing/)） | 多个 curl 块 = 顺序场景，VU 循环执行 | P1 |
| A4 | 数据驱动/关联编辑器 | 无独立编辑器，靠 collection 脚本 | **不做**（curl 无法携带脚本）；记取舍 | 不做 |
| A5 | HAR/Postman 导入 | collection 体系自带 | **不做** v1（P2 再议） | 不做 |

## 板块 B：负载配置

| # | 功能 | Postman 行为（证据） | DBX 插件映射 | 优先级 |
|---|------|---------------------|--------------|--------|
| B1 | 虚拟用户数（VU） | 纯 VU 模型，无 RPS 目标（[CLI 文档](https://learning.postman.com/docs/postman-cli/postman-cli-performance)） | 表单字段 `vu` | P0 |
| B2 | 时长 | 整分钟（`--duration`，不接受 `30s` 单位） | 秒级更友好，UI 换算 | P0 |
| B3 | 负载曲线 ×4 | `fixed` / `ramp-up` / `spike` / `peak`，`--load-segments` 分阶段、`--base-vu`/`--peak-vu` 定底峰（同上 CLI 文档） | 4 曲线算法见 engine-design.md §3 | P0 |
| B4 | RPS 目标模型 | 无（官方配 RPS 换算计算器间接支持） | **不做** | 不做 |
| B5 | think-time/思考时间 | 无独立配置（序列本身耗时即间隔） | **不做** v1 | 不做 |

## 板块 C：执行

| # | 功能 | Postman 行为（证据） | DBX 插件映射 | 优先级 |
|---|------|---------------------|--------------|--------|
| C1 | 本地执行 | 负载来自运行 Postman 的机器（[配置文档](https://learning.postman.com/docs/tests-and-scripts/performance-testing/performance-test-configuration)） | Go sidecar 本地执行 | P0 |
| C2 | 云执行 | Postman 云基础设施，宣传百万 VU（[产品页](https://www.postman.com/product/performance-testing/)）；旧引擎标准版 ~500 VU（[官方公告 #13946](https://github.com/postmanlabs/postman-app-support/issues/13946)） | **不做**；容量⚠️估算 1–3 万 RPS 见引擎附录 | 不做 |
| C3 | 中途停止/调整 | Summary 实时可见，可随时停（[指标文档](https://learning.postman.com/docs/tests-and-scripts/performance-testing/performance-test-metrics)） | `apiload/stop`，曲线不留残影 | P0 |
| C4 | 分布式执行 | 无（云即托管） | **不做** | 不做 |

## 板块 D：实时指标

| # | 功能 | Postman 行为（证据） | DBX 插件映射 | 优先级 |
|---|------|---------------------|--------------|--------|
| D1 | 实时吞吐/响应时间/错误 | Summary 标签页实时刷新（[指标文档](https://learning.postman.com/docs/tests-and-scripts/performance-testing/performance-test-metrics)） | sidecar 1Hz → `apiload.tick` → 手写 canvas：RPS、p95、错误率三线 | P0 |
| D2 | 失败断言计数 | `pm.test()` 在压测下执行 | **不做**脚本断言；错误率即信号 | 不做 |

## 板块 E：结果与报告（跑完）

行业惯例（`行业` 证据：[hey 输出](https://github.com/rakyll/hey)、[vegeta 报告](https://github.com/tsenart/vegeta)、[k6 指标](https://grafana.com/docs/k6/latest/)）→ **5 层结果设计**（用户拍板的交付标准）：

| 层 | 内容 | 优先级 |
|---|------|--------|
| E1 结论卡片 | 请求总数/错误率/RPS/min-avg-p50-p95-p99-max + **阈值绿红判定**（跑完 3 秒内知道行不行） | P0 |
| E2 实时曲线 | RPS、p95、错误率随时间（掉坑/劣化一目了然） | P0 |
| E3 延迟直方图 | 分桶分布 + p50/p90/p95/p99 标尺（单峰 vs 长尾） | P0 |
| E4 错误分类 | 超时/连接失败/4xx/5xx 各计数 | P0 |
| E5 TOP 样本 | 最慢/失败请求 TOP N（时间点、状态码、响应体截断） | P1 |
| E6 历史+基线 | 运行列表（存完整 summary）+ **点行回看完整详情** + 与上次通过基线对比 p95/RPS 百分比（对标 Postman "slips behind last good baseline"） | P1 |

## 板块 F：门禁与集成

| # | 功能 | Postman 行为（证据） | DBX 插件映射 | 优先级 |
|---|------|---------------------|--------------|--------|
| F1 | 阈值门禁 | CLI `--pass-if`：`avg/p90/p95/p99/error_rate/rps`，不达标退出码非零（[CLI 文档](https://learning.postman.com/docs/postman-cli/postman-cli-performance)） | 结果卡片红绿判定（UI 版门禁，无 CI 需求） | P0 |
| F2 | 基线对比 | "fail CI when a run slips behind your last good baseline"（[产品页](https://www.postman.com/product/performance-testing/)） | storage 摘要 diff | P1 |
| F3 | CI/导出 | `postman performance` CLI + 退出码 | **不做**（插件内无 CI 语义） | 不做 |

## 板块 G：安全与审查护栏（#680 实际标准，硬性）

| # | 护栏 | 证据 | 要求 |
|---|------|------|------|
| G1 | 量化二次确认 | #680 审查："破坏性操作都有带影响量的二次确认" | 启动弹窗：完整目标 URL + 预估总请求量 + "我有权压测该目标"勾选 |
| G2 | 零默认/硬编码目标 | #680 审查："无遥测/硬编码域名" | 目标全部用户输入；placeholder 不含可识别域名 |
| G3 | TLS 跳过显式化 | 对应 curl `-k` | 独立勾选、**默认关**，弹窗里可见 |
| G4 | 凭据仅内存 | #680："会话口令只在内存" | `-u` 密码不落 storage/事件/日志/stdout |
| G5 | 披露如实 | CONTRIBUTING 第 4 条（模板 8 段） | PR 写明"高频出站流量仅到用户粘贴并确认的目标" |
| G6 | AI 触发面 | #680 放行依据："未声明 mcp contribution，写操作不会被 AI 触发" | **v1 不声明 MCP**，压测仅用户手动启动（保住这行放行推理） |

## 高危错误台账（追加不删除）

| # | 错误 | 后果 | 正确做法 |
|---|------|------|---------|
| M001 | UI 直连 fetch 目标接口 | CORS 预检/opaque origin/CSP 三连死 | 流量全走 sidecar |
| M002 | 逐请求推送指标事件 | UI 卡死 | 1Hz 聚合推送 |
| M003 | 无量化确认/带默认目标启动 | 审查打回 | G1+G2 |
| M004 | v1 塞进 RPS 模型/分布式/MCP/HAR | 工期与审查面双爆 | 记"明确不做"，P2 再议 |
| M005 | `-u` 密码进 storage/日志 | 泄密（审查项） | 仅内存 |
| M006 | 宣传 ⚠️ 估算 RPS 数字 | 实测打脸 | M1 实测升档后引用 |
| M007 | 图表引 CDN | 沙箱 CSP 拒载（skill 硬规则 5） | 手写 canvas 或本地打包，绝不引 CDN |

## 版本历史

- v0.1.0（2026-12）：初版。7 板块矩阵（A~G）基于 Postman 官方文档/博客 + 行业输出惯例建立；
  5 层结果设计与审查护栏（G1-G6）固化；M001-M007 台账开张；⚠️ 项：容量估算、`host.workbench` 必要性。
- v0.1.1（2026-12-12）：E6 升级——历史存完整 summary、点行回看详情（原纯摘要方案取消，
  用户验收反馈）；容量 ⚠️ 升档为实测 88,384 RPS；D1/M007 图表改手写 canvas。
