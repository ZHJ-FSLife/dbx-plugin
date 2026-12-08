# ActiveMQ Classic Web 控制台 · 全功能矩阵（DBX 插件需求基线）

> 证据档位：`官方` = activemq.apache.org 文档/Javadoc；`第三方` = 实测博客/教程；`⚠️` = 未获直接证据，**落地前必须实测**。
> 纪律：**升档不删行**——实测后改档位、补来源，不删除条目。发现新功能 → append。
> 来源缩写：REST=`/components/classic/documentation/rest`；JMX=`/components/classic/documentation/jmx`；
> ADV=`/components/classic/documentation/advisory-message`；WC=`/components/classic/documentation/web-console`；
> REIN=reintech.io/blog/activemq-web-console-features-troubleshooting；CP=blog.christianposta.com/hawtio-activemq；
> QVM/DSV/JSV=QueueView/DurableSubscriptionView/JobSchedulerView MBean Javadoc。

优先级默认档：P0=MVP 必须 / P1=第二迭代 / P2=低频观测 / X=明确不做（须写原因）。

---

## A. 首页 / Dashboard 概览

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| A1 | Broker 运行时长（uptime） | 官方 | REIN/CP | Jolokia `BrokerView` | 概览卡片 | P0 | |
| A2 | 队列/主题总数统计 | 第三方 | REIN | Jolokia | 概览卡片 | P0 | |
| A3 | 内存使用率（memory usage %） | 第三方 | REIN/CP | Jolokia `BrokerView.MemoryUsage` | 概览进度条 | P0 | |
| A4 | 持久化存储使用率（store percent） | 第三方 | REIN/CP | Jolokia `PersistenceAdapter` | 概览进度条 | P0 | |
| A5 | 入队/出队速率（enqueue/dequeue rates） | 第三方 | REIN/CP | Jolokia `DestinationView` 统计 | 概览/列表列 | P1 | |
| A6 | 连接器端口一览（OpenWire/STOMP/AMQP/MQTT/WS） | ⚠️ | 推断自 hawtio 页+CP | Jolokia `TransportConnector` | 概览列表 | P1 | 落地前实测 |
| A7 | Broker 健康色指示（内存/store 超限告警） | 第三方 | CP | Jolokia | 概览告警条 | P1 | |
| A8 | 连接器/目的地数量趋势图 | ⚠️ | CP 提及"visual indications" | — | 首版用数字卡片替代 | P2 | 图表非必需 |

## B. Queues 列表与统计

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| B1 | 队列列表：Pending 消息数 | 官方 | REIN(deepwiki 同) | Jolokia `DestinationView` | 队列表列 | P0 | |
| B2 | 队列列表：Consumer 数 | 第三方 | REIN | Jolokia | 队列表列 | P0 | |
| B3 | 队列列表：Enqueued/Dequeued 累计 | 第三方 | REIN | Jolokia | 队列表列 | P0 | |
| B4 | 队列内存占用 | 第三方 | REIN | Jolokia `memoryUsage` | 队列表列 | P1 | |
| B5 | 队列排序/过滤/搜索 | ⚠️ | 控制台常见能力 | — | 前端本地实现，无协议依赖 | P1 | |
| B6 | 队列详情页（点击队列名进入） | 第三方 | REIN | — | Workbench 路由 | P0 | |

## C. 消息级操作（核心）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| C1 | Browse：只读浏览队列消息（ID+时间戳列表） | 官方 | REIN/deepwiki | Jolokia `QueueViewMBean.browse()` 或 REST | 消息列表面板 | P0 | browse 不消费消息 |
| C2 | 消息详情：body 查看 | 官方 | REIN | 同上 | 详情抽屉（text/JSON/hex 渲染） | P0 | |
| C3 | 消息详情：JMS 标准头（messageId/correlationId/priority/expiry/timestamp/replyTo/type） | 官方 | REIN | 同上 | 详情抽屉 headers 区 | P0 | |
| C4 | 消息详情：自定义 properties | 官方 | REIN | 同上 | 详情抽屉 properties 区 | P0 | |
| C5 | Send：发送测试消息（body+自定义属性+持久化模式） | 官方 | REIN/deepwiki | REST POST 或 Jolokia `sendTextMessage` | 发送表单 | P0 | |
| C6 | Send：priority、TTL/过期、correlationId 等头 | 第三方 | REIN/SO | 同上 | 发送表单高级区 | P1 | 证据为控制台表单+SO 问答 |
| C7 | Receive：消费一条消息（不入队直接取走） | 官方 | deepwiki/REST | REST GET/DELETE（one-shot consumer） | "消费一条"按钮 | P1 | 破坏性，需确认 |
| C8 | Move：消息移动到其他队列（DLQ 恢复主路径） | 官方 | REIN/deepwiki | Jolokia `moveMessage(s)` | 批量/单条 move | P0 | 二次确认+目标队列选择 |
| C9 | Delete：删除单条消息 | 官方 | REIN/deepwiki | Jolokia `removeMessage(s)` | 单条/批量删除 | P0 | 二次确认 |
| C10 | Purge：清空队列全部消息 | 官方 | REIN | Jolokia `purge()` | 队列操作按钮 | P0 | 二次确认+显示条数 |
| C11 | 批量选择消息（全选/多选后 move/delete） | ⚠️ | 控制台常见 | Jolokia `removeMessages`/`moveMessages`（带 selector） | 列表多选 | P1 | 用 selector 实现批量 |
| C12 | Selector 过滤浏览（按属性筛消息） | 官方 | REST(selector 头)+JMX | REST 头 `activemq-selector` / Jolokia selector 参数 | 搜索框 | P1 | |
| C13 | 消息 body 类型识别（Text/Bytes/Map/Object） | 第三方 | REIN(text or XML) | Jolokia 返回 CompositeData | 详情渲染分支 | P1 | Object/Map 只做降级展示 |

## D. 目的地管理（创建/删除）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| D1 | Create：创建队列（Queues→Create） | 官方 | REIN | Jolokia `BrokerView.addQueue` / REST | "新建队列"表单 | P0 | |
| D2 | Create：创建主题（Topics→Create） | 官方 | REIN | Jolokia `addTopic` | "新建主题"表单 | P0 | |
| D3 | Delete：删除整个队列（含残留消息） | 官方 | REIN(deepwiki Delete) | Jolokia `removeQueue` | 队列操作 | P0 | 二次确认+显示残留条数 |
| D4 | Delete：删除主题 | 第三方 | REIN(语境) | Jolokia `removeTopic` | 主题操作 | P1 | ⚠️老控制台删除主题入口需实测 |
| D5 | DLQ 查看（`ActiveMQ.DLQ` 等死信队列） | 官方 | REIN/ADV | 普通队列浏览 + `MessageDLQd` advisory | DLQ 快捷入口/徽标 | P0 | DLQ 即普通队列，复用 B/C 能力 |

## E. 消费者 / 生产者视图

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| E1 | Active Consumers 列表（Consumer ID/Client ID/Session ID/Pending Queue Size） | 第三方 | REIN | Jolokia `DestinationView.ConsumerInfo` | 队列详情 Tab | P1 | |
| E2 | Active Producers 列表 | 第三方 | REIN | Jolokia `ProducerInfo` | 队列详情 Tab | P2 | |
| E3 | 手动向队列添加/移除消费者（console 的 add/remove consumer） | ⚠️ | 常见控制台功能 | Jolokia `addConsumer/removeConsumer` | 队列详情操作 | P2 | 实测后定；破坏性需确认 |
| E4 | 暂停/恢复队列投递（pause） | ⚠️ | JMX 存在 pause 能力 | Jolokia `DestinationView.pause` | 队列操作 | P2 | 实测后定 |
| E5 | 消费者速率/在途消息数 | ⚠️ | CP 提及 enqueue/dequeue 视觉 | Jolokia | 列/详情 | P2 | |

## F. Topics 与持久订阅

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| F1 | 主题列表+统计（同 B1-B3） | 第三方 | REIN | Jolokia `DestinationView` | 主题列表 | P0 | |
| F2 | 持久订阅列表（Durable Subscribers） | 官方 | DSV Javadoc | Jolokia `DurableSubscriptionView` | 主题详情 Tab | P1 | |
| F3 | 浏览持久订阅积压消息 `browse()/browseAsTable()` | 官方 | DSV Javadoc | Jolokia | 消息列表（复用 C 面板） | P1 | |
| F4 | 销毁持久订阅 `destroy()` | 官方 | DSV Javadoc | Jolokia | 订阅操作 | P1 | 二次确认（消息不再为该订阅保存） |
| F5 | 订阅游标积压 `cursorSize()` | 官方 | DSV Javadoc | Jolokia | 订阅列表列 | P2 | |
| F6 | 消息发送到主题（无订阅即丢弃的语义提示） | 官方 | ADV(NoConsumer advisory) | REST/Jolokia | 发送表单提示文案 | P1 | |

## G. Scheduled（定时消息）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| G1 | 定时消息列表（Scheduled tab / job store） | 官方 | JSV+SO("Scheduled tab") | Jolokia `JobSchedulerViewMBean.getAllJobs()` | 独立 Tab | P1 | |
| G2 | 按时间范围查询 `getAllJobs(start,finish)` | 官方 | JSV Javadoc | Jolokia | 时间过滤 | P2 | |
| G3 | 任务详情（延迟/重复间隔/下次执行） | ⚠️ | JSV 返回 TabularData 推断 | Jolokia | 详情抽屉 | P1 | 字段结构实测后定 |
| G4 | 删除定时任务 | ⚠️ | JSV 疑有 remove 操作 | Jolokia `removeJob`? | 操作按钮 | P2 | **方法签名待实测，禁止凭记忆写** |

## H. Advisory（告警消息）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| H1 | Advisory 目的地浏览（`ActiveMQ.Advisory.*` 主题） | 官方 | ADV | 普通主题浏览 | 独立 Tab 或过滤器 | P2 | |
| H2 | 告警类型分类（Connection/Producer/Consumer/Queue/Topic/Expired/SlowConsumer/DLQd/FULL…） | 官方 | ADV | 同上 | 类型图例/过滤 | P2 | 类型全表见下文附录 |
| H3 | 按属性过滤（originBrokerId/consumerCount 等） | 官方 | ADV(selector 示例) | selector | 过滤框 | P2 | |
| H4 | 告警实时订阅推送 | ⚠️ | ADV 订阅语义 | Sidecar 长连接 | P2 | 需 STOMP，首版不做实时 |

## I. Connections / Sessions

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| I1 | 活动连接列表 | ⚠️ | JMX Connection 层级(JMX doc) | Jolokia `ConnectionView` | 独立 Tab | P1 | 控制台入口名实测定 |
| I2 | 会话（Sessions）列表 | ⚠️ | 同上 | Jolokia `SessionView` | Tab 子页 | P2 | |
| I3 | 连接详情（client id/地址/协议/创建时间） | ⚠️ | — | Jolokia | 详情抽屉 | P1 | |
| I4 | 断开指定连接 | ⚠️ | 控制台常见 destroy 操作 | Jolokia `closeConnection`? | 操作按钮 | P2 | 破坏性；方法名待实测 |
| I5 | 全局 Producers/Consumers 列表（跨目的地） | ⚠️ | CP MBean 树描述 | Jolokia | Tab | P2 | 与 E1/E2 区分：全局 vs 每队列 |

## J. Broker 管理与 hawtio 附加能力

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| J1 | Broker 启动/停止 `start/stop` | 官方 | JMX doc | Jolokia `BrokerView` | 概览操作 | P2 | 破坏性，生产禁默认暴露 |
| J2 | 重置统计 `resetStatistics` | 官方 | JMX doc | Jolokia | 概览操作 | P2 | |
| J3 | 手动 GC `gc` | 官方 | JMX doc | Jolokia | 概览操作 | P2 | |
| J4 | 健康检查 `Health` MBean | 官方 | JMX doc | Jolokia | 概览状态 | P1 | |
| J5 | 持久化适配器详情（store limit/usage） | 官方 | JMX doc(PersistenceAdapter) | Jolokia | 概览详情 | P1 | |
| J6 | 通用 JMX MBean 浏览树 | 第三方 | CP | Jolokia `list` | **X** | X | 通用浏览器偏离插件定位；确需时做"高级 JMX"放 P3+ |
| J7 | Operations 面板（常用 MBean 操作聚合） | 第三方 | CP | — | **X** | X | 被各功能页自身按钮替代 |
| J8 | Connect 标签（连接远程 JMX host/port/path） | 第三方 | CP | — | **X** | X | DBX connection-provider 已覆盖连接管理 |
| J9 | `terminateJVM` | 官方 | JMX doc | — | **X** | X | 危险，明确不做 |
| J10 | web-samples Demo 页 | 官方 | REST doc 链接 | — | **X** | X | 与管理台无关 |

---

## 附录 1：Advisory 类型全表（来源：官方 ADV 文档）

- 客户端：`Advisory.Connection`、`Advisory.Producer.{Queue,Topic}`、`Advisory.Consumer.{Queue,Topic}`（属性 `consumerCount`，可用 selector `consumerCount = 0` 找无消费者目的地）
- 目的地/消息：`Advisory.{Queue,Topic,TempQueue,TempTopic}`、`Advisory.Expired.{Queue,Topic}`、`Advisory.NoConsumer.{Queue,Topic}`（默认关）
- 5.2+：`SlowConsumer.*`、`FastProducer.*`、`MessageDiscarded.*`、`MessageDelivered.*`、`MessageConsumed.*`、`Advisory.FULL`、`Advisory.MasterBroker`
- 5.4+：`MessageDLQd.{Queue,Topic}`（进 DLQ，含 `orignalMessageId`，文档原拼写）
- 5.5+：`Advisory.NetworkBridge`
- 所有 advisory 消息 type=`Advisory`，带 `originBrokerId/Name/URL`；JMX 中目的地以 `ActiveMQ.Advisory.` 为前缀。

## 附录 2：功能归属速查（验收用）

- 控制台有、插件 P0/P1/P2 覆盖：A1-A5,B1-B4,B6,C1-C10,C12-C13,D1-D3,D5,E1,F1-F4,G1,C7…
- 控制台有、插件明确不做（X）：J6,J7,J8,J9,J10 —— 原因见取舍列
- ⚠️ 待实测清单（升档目标）：A6,A8,B5,C11,D4,E3-E5,F6,G3,G4,H4,I1-I5,J10(除外) —— **P0/P1 内的 ⚠️ 优先**：D4,G3,I1,I3

## 错误台账（append-only，永不删改；格式：`ID | 日期 | NEVER | 后果 | 改为 | 场景 | 证据`）

- M001 | 2026-12-08 | 把 ⚠️ 行当已知事实写实现 | 实测打脸/返工 | 先实测升档再实现 | 需求盘点 | skill 设计原则(反幻觉)
- M002 | 2026-12-08 | 假设所有功能都经 Jolokia | 老版本无 Jolokia 时全挂 | 按"通道"列选型，REST servlet 兜底 | 协议设计 | REST doc/CP
- M003 | 2026-12-08 | purge/move/delete 无二次确认 | 生产消息丢失 | 确认框+影响面(条数/目的地) | 操作按钮 | REIN(Purge warning)
- M004 | 2026-12-08 | broker 凭据进 config/context/日志 | 泄密 | `binding:"secret"` Secret Store | 连接表单 | dbx-plugin-dev 硬规则
- M005 | 2026-12-08 | 凭记忆写 MBean 方法签名（如 removeJob/closeConnection） | MethodNotFound 运行时炸 | 查 Javadoc/实测 Jolokia `list` 后写 | G4/I4 实现 | JSV Javadoc 未见 remove 签名
- M006 | 2026-12-08 | 用 STOMP 做"只读浏览消息" | STOMP 无 browse，只能消费，误删消息 | browse 一律走 Jolokia/REST | C1 实现 | "Alternatives to JMS Queue Browser for STOMP" 讨论
- M007 | 2026-12-08 | 把 Artemis 控制台功能混进本矩阵 | 需求错位 | 范围仅 Classic 5.x/6.x | 范围声明 | SKILL.md 边界
- M008 | 2026-12-08 | 实测发现新功能却不回写矩阵 | 基线腐化 | append 新行+升档，记版本历史 | 验收后 | 本 skill 自进化机制

## 版本历史

- v0.1.0（2026-12-08）：初版，10 板块 ~60 项；证据来源交叉核对，⚠️ 行待本地 broker 实测升档。
