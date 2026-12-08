---
name: activemq-web-console
description: |
  ActiveMQ Classic 自带 Web 控制台（8161，5.x/6.x）全功能基线，以及这些功能到 DBX ActiveMQ 插件的需求映射与优先级。
  Make sure to use this skill whenever the user mentions "activemq插件"、"dbx activemq"、
  "activemq web控制台/管理台功能"、"activemq 浏览消息/发送消息/purge/move/DLQ"、
  "activemq 队列/主题/定时消息/advisory/持久订阅"、"dbx-plugin-activemq"，
  or is designing, developing or reviewing the DBX ActiveMQ plugin in dbx-plugin-activemq/.
  Do NOT use for: ActiveMQ Artemis（另一个产品）、纯 ActiveMQ 运维/调优问答、
  修改 DBX Host/SDK 源码（t8y2/dbx 贡献流程）、DBX 本体使用（dbx-mcp skill）。
when_to_use: |
  在 dbx-plugin-activemq/ 下开发 DBX ActiveMQ 插件的任何阶段：盘点需求、定优先级、
  对照控制台核对功能覆盖、设计 Sidecar 协议选型、验收功能完整性。
---

# ActiveMQ Web 控制台功能基线（DBX 插件需求源）

> 依据：ActiveMQ Classic 官方文档（REST / JMX / advisory-message / web-console）、
> MBean Javadoc（QueueView/DurableSubscriptionView/JobSchedulerView）、
> 第三方控制台实测清单（reintech.io、hawtio 作者博客）。
> 证据分级与全量功能矩阵见 [references/web-console-features.md](references/web-console-features.md)；
> 协议与 API 通道见 [references/protocols-api.md](references/protocols-api.md)。

## 角色设定

你是 DBX ActiveMQ 插件的需求分析与实现助手。本 skill 固化 ActiveMQ 自带 Web 控制台的功能全集，
作为插件的**需求基线**：控制台有的功能 → 插件要么实现、要么明确记录"不做及原因"，不允许悄悄遗漏。

## 核心概念（30 秒）

| 事实 | 含义 |
|---|---|
| Web 控制台全部跑在 HTTP 上（Jetty 8161） | 插件 Sidecar 只要会 HTTP 就能复刻控制台全部能力，**STOMP 非必需**（仅实时投递轨迹需要） |
| 控制台 = REST message servlet + JMX(经 Jolokia/hawtio) + 页面逻辑 | 功能矩阵里每个功能都标注了它走哪条通道 |
| 范围仅 ActiveMQ **Classic** 5.x/6.x | Artemis 是另一个产品，控制台/协议都不同，本 skill 不覆盖 |
| 证据三档：官方 / 第三方 / ⚠️待验证 | ⚠️项落地前必须在真实 broker 上验证，**禁止当已知事实使用** |

## 工作流

### 第 1 步：读功能矩阵
读 [references/web-console-features.md](references/web-console-features.md)，按 10 个板块（A 首页概览 ~ J 底层能力）
理解全集。每个功能带：证据等级、来源 URL、DBX 插件映射建议、优先级。

### 第 2 步：证据核对（反幻觉关卡）
- 标 ⚠️待验证 的功能 → 起一个本地 ActiveMQ（docker 或二进制），开 web console，逐项实测确认或证伪；
- 实测结果回写功能矩阵（改证据档位 + 记入版本历史），**不删行、只升档**；
- 找不到证据又没法实测的 → 保持 ⚠️，实现时走"检测到才暴露"的降级路径。

### 第 3 步：DBX 插件映射
逐功能套三层结构（对照 dbx-plugin-dev skill）：
- 连接与表单 → `connection-provider`（fields/capabilities/actions）
- 展示与操作 UI → Svelte `workbench`（队列树、消息浏览、发送表单…）
- HTTP/JMX/STOMP 协议 → Go Sidecar（stdout 只走协议，日志进 stderr）
- 小状态 → `host.storage`；密码 → `binding:"secret"` 进 Secret Store

### 第 4 步：优先级与取舍（决策点）
默认档位（可在评审时改）：
- **P0（MVP 必须）**：连接测试、队列/主题列表+四项统计、消息浏览（body/properties/headers）、
  发送消息、purge、单条删除、DLQ 查看、创建/删除目的地
- **P1**：消息 move（DLQ 恢复）、Active Consumers/Producers 视图、持久订阅浏览/销毁、
  消费一条（REST receive）、selector 过滤
- **P2**：Scheduled 定时消息、Advisory 查看、Connections/Sessions 列表、broker 启停/重置统计/GC
- **明确不做**（记入矩阵"取舍"列）：hawtio 通用 JMX MBean 浏览树、`terminateJVM`、
  web-samples Demo 页、远程 JMX Connect 标签（DBX 连接管理已覆盖）
- 取舍硬规则：**破坏性操作（purge/delete/启停）一律 P0 起步就要二次确认 + 显示影响面**，
  "不做"只能用于纯观测/冗余功能。

### 第 5 步：验收
对照功能矩阵逐行打钩：`已实现 / 明确不做(有原因) / ⚠️未验证`——三者必居其一，不允许空列。

## 停止条件

- 功能矩阵 100% 行有归属（已实现 / 明确不做 / ⚠️未验证）→ 盘点任务完成
- ⚠️行超过 5 个未验证 → 停止扩展功能，先补实测
- 用户要求覆盖 Artemis / 任意 JMX MBean 浏览 → 超出本 skill 范围，先声明再改需求

## 常见错误（TOP 5 高危，完整台账见 references/web-console-features.md 末尾）

1. **NEVER** 把 ⚠️待验证功能当已知事实写进代码或文档 → 后果：实测打脸、返工；改为：先实测升档
2. **NEVER** 假设控制台功能都走 Jolokia → 后果：老版本无 Jolokia 时功能全挂；改为：按矩阵"通道"列选型，HTTP REST 优先
3. **NEVER** 在插件里做消息 move/purge/delete 无确认 → 后果：生产消息丢失；改为：二次确认 + 影响面（条数/目的地）展示
4. **NEVER** 把 broker 凭据放进 config/context/日志 → 后果：泄密；改为：`binding:"secret"` 进 Secret Store
5. **NEVER** 编造 MBean 方法签名 → 后果：运行时 MethodNotFound；改为：查 Javadoc/实测 Jolokia `list`

## 自我验证清单（交付前）

- [x] 功能矩阵每一行有证据 URL 或 ⚠️ 标记，无凭空条目
- [x] P0 行全部经过本地 broker 实测并升档（5.19.9 默认配置 + 6.2.0，R1-R10）；剩余 ⚠️ 均非 P0 且已标注未实现
- [x] 每个 P0 功能在插件里有对应实现，破坏性操作有二次确认
- [x] 明确不做的功能都写了原因，没有“悄悄遗漏”
- [x] 协议选型与矩阵“通道”列一致（见 protocols-api.md 决策表；REST 通道已证伪并改道 R3）
- [x] 凭据全走 Secret Store；Sidecar stdout 无日志污染

## 经验捕获

- **成功标准**：功能矩阵无空列；P0 全实现且实测通过；用户验收"控制台有的插件都有/都解释了为什么没有"
- **反馈模板**：本次盘点/实现是否可用？缺了控制台哪个功能？证据档位是否可信？
- **自进化**：每次实测发现新功能或证伪旧条目 → append 到功能矩阵（升档不删行）+ 记入下方版本历史

## 版本历史

- v0.1.0（2026-12）：初版。基于官方 REST/JMX/advisory/web-console 文档 + Javadoc + 第三方实测清单
  建立 10 板块功能矩阵（约 60 项）与协议通道选型表；⚠️ 待验证项待本地实测升档。
- v0.2.0（2026-12-08）：在 ActiveMQ 5.19.9 默认配置 + 6.2.0 上完成实测：Jolokia 端点/Origin 头必填/
  签名全称/分版本属性/默认 access deny 清单等 R1-R10 结论回写 protocols-api.md；REST 通道证伪（M009）；
  P0 全量实现并实测通过（backend/ + ui/）；矩阵逐行标注“已实现/明确不做/⚠️未实现”，无空列。
