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
| A1 | Broker 运行时长（uptime） | 官方+实测 | REIN/CP；5.19.9/6.2.0 `read Uptime` | Jolokia `BrokerView` | 概览卡片（已实现） | P0 | ✅R6 |
| A2 | 队列/主题总数统计 | 第三方→实测 | REIN；分版本计数属性实测(R6)，概览 best-effort 读取 | Jolokia | 概览卡片（已实现） | P0 | 升档 |
| A3 | 内存使用率（memory usage %） | 实测 | 两版本 `MemoryPercentUsage` | Jolokia `BrokerView.MemoryPercentUsage` | 概览进度条（已实现） | P0 | 升档：属性名实测为 `MemoryPercentUsage` |
| A4 | 持久化存储使用率（store percent） | 实测 | 两版本 `StorePercentUsage` | Jolokia `BrokerView.StorePercentUsage` | 概览进度条（已实现） | P0 | 升档：BrokerView 自带，不需单独读 PersistenceAdapter |
| A5 | 入队/出队速率（enqueue/dequeue rates） | 第三方→实测 | REIN/CP；累计值 `TotalEnqueueCount/TotalDequeueCount` 实测可读 | Jolokia `DestinationView` 统计 | 概览累计值（已实现，速率 P2 未做） | P1 | 升档：累计数可读；"速率"需两次采样，首版只展示累计 |
| A6 | 连接器端口一览（OpenWire/STOMP/AMQP/MQTT/WS） | 第三方→实测(存在) | `connector=clientConnectors` MBean 实测存在(R10)；各 connector 属性读取待补 | Jolokia `TransportConnector` | 概览列表 | P1 | MBean 已定位，属性未读 |
| A7 | Broker 健康色指示（内存/store 超限告警） | 第三方→实测 | CP；`Health` MBean `CurrentStatus` 实测返回 Good | Jolokia | 概览健康状态（已实现） | P1 | 升档：Health 可读；阈值告警为 UI 本地判断 |
| A8 | 连接器/目的地数量趋势图 | ⚠️ | CP 提及"visual indications" | — | 首版用数字卡片替代 | P2 | 图表非必需 |

## B. Queues 列表与统计

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| B1 | 队列列表：Pending 消息数 | 官方+实测 | `QueueSize` 批量 read 实测 | Jolokia `DestinationView` | 队列表列（已实现） | P0 | 升档 |
| B2 | 队列列表：Consumer 数 | 实测 | `ConsumerCount` 批量 read 实测 | Jolokia | 队列表列（已实现） | P0 | 升档 |
| B3 | 队列列表：Enqueued/Dequeued 累计 | 实测 | `EnqueueCount/DequeueCount` 批量 read 实测 | Jolokia | 队列表列（已实现） | P0 | 升档 |
| B4 | 队列内存占用 | 实测 | `MemoryPercentUsage` 批量 read 实测 | Jolokia `MemoryPercentUsage` | 队列表列（已实现） | P1 | 升档 |
| B5 | 队列排序/过滤/搜索 | 实测 | 控制台常见能力；插件端本地过滤 | — | 前端本地实现（已实现搜索） | P1 | 无协议依赖 |
| B6 | 队列详情页（点击队列名进入） | 第三方 | REIN | — | Workbench 路由（已实现） | P0 | |

## C. 消息级操作（核心）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| C1 | Browse：只读浏览队列消息（ID+时间戳列表） | 官方+实测 | 5.19.9 `browse()` 实测；REST 通道默认关闭(R3) | Jolokia `QueueViewMBean.browse()` | 消息列表面板（已实现） | P0 | browse 不消费消息；签名须写 `browse()`(R4) |
| C2 | 消息详情：body 查看 | 官方+实测 | `Text` 字段实测（R5） | 同上 | 详情抽屉（text/JSON 渲染，已实现） | P0 | hex/Bytes 降级未做（P1） |
| C3 | 消息详情：JMS 标准头 | 官方+实测 | 字段集实测（R5） | 同上 | 详情抽屉 headers 区（已实现） | P0 | |
| C4 | 消息详情：自定义 properties | 官方+实测 | 分型 Map 合并实测（R5） | 同上 | 详情抽屉 properties 区（已实现） | P0 | |
| C5 | Send：发送测试消息（body+自定义属性+持久化模式） | 官方+实测 | Jolokia `sendTextMessage(Map,String)`/`(String)` 实测；REST 已证伪(R3) | Jolokia `sendTextMessage` | 发送表单（已实现 body+属性） | P0 | 持久化模式：MBean 无开关，按 JMS 默认 PERSISTENT，UI 不假装可切 |
| C6 | Send：priority、TTL/过期、correlationId 等头 | 第三方 | REIN/SO | `sendTextMessage` 变体 | 发送表单高级区 | P1 | 未实现（签名实测：4 个重载均不带 TTL/priority 参数，需 STOMP 或 advisory 才能控） |
| C7 | Receive：消费一条消息（不入入队直接取走） | 官方→降级 | REST one-shot 实测默认禁用(R3) | 降级：browse+removeMessage（非原子） | “消费一条”按钮 | P1 | ⚠️未实现：非原子语义需 UI 明确标注，排入下一轮 |
| C8 | Move：消息移动到其他队列（DLQ 恢复主路径） | 官方+实测 | `moveMessageTo(String,String)` 实测 | Jolokia `moveMessageTo` | 单条 move（已实现） | P0 | 二次确认+目标队列 datalist |
| C9 | Delete：删除单条消息 | 官方+实测 | `removeMessage(String)` 实测 | Jolokia `removeMessage` | 单条删除（已实现） | P0 | 二次确认（已实现） |
| C10 | Purge：清空队列全部消息 | 官方+实测 | `purge()` 实测 | Jolokia `purge()` | 队列操作（已实现） | P0 | 二次确认+显示待清条数（已实现） |
| C11 | 批量选择消息（全选/多选后 move/delete） | ⚠️ | 控制台常见 | Jolokia `removeMessages`/`moveMessages`（带 selector） | 列表多选 | P1 | ⚠️未实现；方法名未实测，禁止凭记忆写(M005) |
| C12 | Selector 过滤浏览（按属性筛消息） | 官方+实测 | `browse(String selector)` 实测（R4） | Jolokia selector 参数 | 过滤输入框（已实现） | P1 | REST 头通道已证伪，不依赖 |
| C13 | 消息 body 类型识别（Text/Bytes/Map/Object） | 第三方 | REIN(text or XML) | Jolokia 返回 CompositeData | 详情渲染分支 | P1 | 首版仅 Text；Object/Bytes 降级展示未做 |

## D. 目的地管理（创建/删除）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| D1 | Create：创建队列（Queues→Create） | 官方+实测 | `addQueue(String)` 实测 | Jolokia `BrokerView.addQueue` | "新建目的地"表单（已实现） | P0 | |
| D2 | Create：创建主题（Topics→Create） | 官方+实测 | `addTopic(String)` 同签名族；主题创建走同一表单 | Jolokia `addTopic` | 同上（已实现） | P0 | |
| D3 | Delete：删除整个队列（含残留消息） | 官方+实测 | `removeQueue(String)` 实测 | Jolokia `removeQueue` | 队列操作（已实现） | P0 | 二次确认+显示残留条数（已实现） |
| D4 | Delete：删除主题 | 第三方 | REIN(语境)；`removeTopic` 未单独实测 | Jolokia `removeTopic` | 主题操作（已实现，同 D3 路径） | P1 | 代码路径与 removeQueue 一致，目标 broker 实测待补 |
| D5 | DLQ 查看（`ActiveMQ.DLQ` 等死信队列） | 官方+实测 | 两版本均搜到 `ActiveMQ.DLQ`，复用普通队列能力 | 普通队列浏览 | DLQ 徽标（已实现） | P0 | DLQ 即普通队列，复用 B/C 能力 |

## E. 消费者 / 生产者视图

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| E1 | Active Consumers 列表（Consumer ID/Client ID/Session ID/Pending Queue Size） | 第三方 | REIN | Jolokia `DestinationView.ConsumerInfo` | 队列详情 Tab | P1 | ⚠️未实现 |
| E2 | Active Producers 列表 | 第三方 | REIN | Jolokia `ProducerInfo` | 队列详情 Tab | P2 | ⚠️未实现 |
| E3 | 手动向队列添加/移除消费者（console 的 add/remove consumer） | ⚠️ | 常见控制台功能 | Jolokia `addConsumer/removeConsumer` | 队列详情操作 | P2 | ⚠️未实测未实现；破坏性需确认 |
| E4 | 暂停/恢复队列投递（pause） | ⚠️ | JMX 存在 pause 能力；**操作本身在默认 access 被 deny(R8)** | Jolokia `DestinationView.pause` | 队列操作 | P2 | ⚠️默认配置下 403，需管理员改 access 文件；未实现 |
| E5 | 消费者速率/在途消息数 | ⚠️ | CP 提及 enqueue/dequeue 视觉 | Jolokia | 列/详情 | P2 | ⚠️未实测 |

## F. Topics 与持久订阅

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| F1 | 主题列表+统计（同 B1-B3） | 第三方→实测 | 5.19.9/6.2.0 `destinationType=Topic,*` 批量 read 实测 | Jolokia `DestinationView` | 主题列表（已实现） | P0 | 升档 |
| F2 | 持久订阅列表（Durable Subscribers） | 官方 | DSV Javadoc | Jolokia `DurableSubscriptionView` | 主题详情 Tab | P1 | ⚠️未实现；签名以实测 list 为准(M005) |
| F3 | 浏览持久订阅积压消息 `browse()/browseAsTable()` | 官方 | DSV Javadoc | Jolokia | 消息列表（复用 C 面板） | P1 | ⚠️未实现 |
| F4 | 销毁持久订阅 `destroy()` | 官方 | DSV Javadoc | Jolokia | 订阅操作 | P1 | 二次确认（消息不再为该订阅保存）；⚠️未实现 |
| F5 | 订阅游标积压 `cursorSize()` | 官方 | DSV Javadoc | Jolokia | 订阅列表列 | P2 | ⚠️未实现 |
| F6 | 消息发送到主题（无订阅即丢弃的语义提示） | 官方 | ADV(NoConsumer advisory) | Jolokia | 发送表单提示文案 | P1 | ⚠️文案未实现 |

## G. Scheduled（定时消息）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| G1 | 定时消息列表（Scheduled tab / job store） | 官方 | JSV+SO("Scheduled tab") | Jolokia `JobSchedulerViewMBean.getAllJobs()` | 独立 Tab | P1 | ⚠️未实现 |
| G2 | 按时间范围查询 `getAllJobs(start,finish)` | 官方 | JSV Javadoc | Jolokia | 时间过滤 | P2 | ⚠️未实现 |
| G3 | 任务详情（延迟/重复间隔/下次执行） | ⚠️ | JSV 返回 TabularData 推断 | Jolokia | 详情抽屉 | P1 | 字段结构实测后定；未实现 |
| G4 | 删除定时任务 | ⚠️ | JSV 疑有 remove 操作；**默认 access 已 deny `removeJob`(R8)** | Jolokia `removeJob`? | 操作按钮 | P2 | **方法签名待实测，禁止凭记忆写**；未实现 |

## H. Advisory（告警消息）

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| H1 | Advisory 目的地浏览（`ActiveMQ.Advisory.*` 主题） | 官方 | ADV | 普通主题浏览 | 独立 Tab 或过滤器 | P2 | ⚠️未实现（主题列表默认含 advisory，可直接浏览） |
| H2 | 告警类型分类（Connection/Producer/Consumer/Queue/Topic/Expired/SlowConsumer/DLQd/FULL…） | 官方 | ADV | 同上 | 类型图例/过滤 | P2 | 类型全表见下文附录 |
| H3 | 按属性过滤（originBrokerId/consumerCount 等） | 官方 | ADV(selector 示例) | selector | 过滤框 | P2 | 未实现（C12 selector 基础已具备） |
| H4 | 告警实时订阅推送 | ⚠️ | ADV 订阅语义 | Sidecar 长连接 | P2 | 需 STOMP，首版不做实时；未实现 |

## I. Connections / Sessions

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| I1 | 活动连接列表 | ⚠️ | JMX Connection 层级(JMX doc) | Jolokia `ConnectionView` | 独立 Tab | P1 | 控制台入口名实测定；未实现 |
| I2 | 会话（Sessions）列表 | ⚠️ | 同上 | Jolokia `SessionView` | Tab 子页 | P2 | ⚠️未实现 |
| I3 | 连接详情（client id/地址/协议/创建时间） | ⚠️ | — | Jolokia | 详情抽屉 | P1 | ⚠️未实现 |
| I4 | 断开指定连接 | ⚠️ | 控制台常见 destroy 操作 | Jolokia `closeConnection`? | 操作按钮 | P2 | 破坏性；方法名待实测，未实现 |
| I5 | 全局 Producers/Consumers 列表（跨目的地） | ⚠️ | CP MBean 树描述 | Jolokia | Tab | P2 | 与 E1/E2 区分：全局 vs 每队列；未实现 |

## J. Broker 管理与 hawtio 附加能力

| ID | 功能 | 证据 | 来源 | 通道 | DBX 插件映射 | P | 取舍 |
|----|------|------|------|------|--------------|---|------|
| J1 | Broker 启动/停止 `start/stop` | 官方+实测 | 默认 access **deny `stop`(R8)** | Jolokia `BrokerView` | 概览操作 | P2 | 破坏性，生产禁默认暴露；未实现 |
| J2 | 重置统计 `resetStatistics` | 官方 | JMX doc（未实测，未实现） | Jolokia | 概览操作 | P2 | ⚠️未实现 |
| J3 | 手动 GC `gc` | 官方+实测 | **默认 access deny `gc` → 403(R8)** | Jolokia | 概览操作 | P2 | 默认配置下不可用；未实现 |
| J4 | 健康检查 `Health` MBean | 官方+实测 | `service=Health` `CurrentStatus:Good` 实测(R10) | Jolokia | 概览状态（已实现） | P1 | 升档 |
| J5 | 持久化适配器详情（store limit/usage） | 官方 | JMX doc(PersistenceAdapter)；store% 已由 BrokerView 提供(A4) | Jolokia | 概览详情 | P1 | 未单独实现 |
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

## 附录 2：功能归属速查（验收用，2026-12-08 首版实现后盘点）

- **已实现（P0 全量 + 部分 P1）**：A1,A2,A3,A4,A7*,B1-B6,C1-C5*,C8-C10,C12,D1-D3,D5,F1,J4 —— 对应 `backend/` RPC + `ui/index.html`
- **明确不做（X）**：J6,J7,J8,J9,J10 —— 原因见取舍列
- **⚠️ 未验证/未实现（不占 P0）**：A5(速率),A6(属性),A8,B5(排序),C6,C7,C11,C13,D4,E1-E5,F2-F6,G1-G4,H1-H4,I1-I5,J1,J2,J3,J5 —— 其中 P0/P1 内的 ⚠️ 优先升档：**D4,G3,I1,I3,C7**
- 验收判定：P0 全部已实现且在 5.19.9/6.2.0 实测通过；无 P0 空列；⚠️ 行均标注未实现状态（不冒充已做）

> *C5 持久化模式、C7 消费一条为部分实现/降级，原因见该行取舍列。

## 错误台账（append-only，永不删改；格式：`ID | 日期 | NEVER | 后果 | 改为 | 场景 | 证据`）

- M001 | 2026-12-08 | 把 ⚠️ 行当已知事实写实现 | 实测打脸/返工 | 先实测升档再实现 | 需求盘点 | skill 设计原则(反幻觉)
- M002 | 2026-12-08 | 假设所有功能都经 Jolokia | 老版本无 Jolokia 时全挂 | 按"通道"列选型，REST servlet 兜底 | 协议设计 | REST doc/CP
- M003 | 2026-12-08 | purge/move/delete 无二次确认 | 生产消息丢失 | 确认框+影响面(条数/目的地) | 操作按钮 | REIN(Purge warning)
- M004 | 2026-12-08 | broker 凭据进 config/context/日志 | 泄密 | `binding:"secret"` Secret Store | 连接表单 | dbx-plugin-dev 硬规则
- M005 | 2026-12-08 | 凭记忆写 MBean 方法签名（如 removeJob/closeConnection） | MethodNotFound 运行时炸 | 查 Javadoc/实测 Jolokia `list` 后写 | G4/I4 实现 | JSV Javadoc 未见 remove 签名
- M006 | 2026-12-08 | 用 STOMP 做"只读浏览消息" | STOMP 无 browse，只能消费，误删消息 | browse 一律走 Jolokia/REST | C1 实现 | "Alternatives to JMS Queue Browser for STOMP" 讨论
- M007 | 2026-12-08 | 把 Artemis 控制台功能混进本矩阵 | 需求错位 | 范围仅 Classic 5.x/6.x | 范围声明 | SKILL.md 边界
- M008 | 2026-12-08 | 实测发现新功能却不回写矩阵 | 基线腐化 | append 新行+升档，记版本历史 | 验收后 | 本 skill 自进化机制
- M009 | 2026-12-08 | 假设 REST MessageServlet 默认可用（矩阵 C5/C7 原通道） | 5.19.9 默认 web.xml 已注释禁用，功能上线即 404 | 发送改走 Jolokia；消费降级为 browse+removeMessage 并标注非原子 | 协议设计 | 实测 R3
- M010 | 2026-12-08 | 拼 MBean objectName 时凭记忆排序 | 批量 read 的 key 对不上，统计列全空 | 按 Jolokia 规范字母序拼接并用返回 key 校验 | destinations 实现 | 实测 R9
- M011 | 2026-12-08 | 漏掉 Origin/Referer 头直连 Jolokia | 403 `Origin null is not allowed`，看似鉴权失败误导排查 | sidecar 固定带 Origin+Referer，文档写明 | jolokia client | 实测 R1
- M012 | 2026-12-08 | 一次性读齐所有 Broker 属性 | 5.x 无 `TotalQueuesCount` → 整个 overview 404 | 核心属性 + 版本差异属性分两次 best-effort 读 | overview 实现 | 实测 R6

## 版本历史

- v0.1.0（2026-12-08）：初版，10 板块 ~60 项；证据来源交叉核对，⚠️ 行待本地 broker 实测升档。
- v0.2.0（2026-12-08）：在 5.19.9 默认配置 + 6.2.0 上实测升档（R1-R10 回写 protocols-api.md）；
  C1-C5/C8-C10/C12、B1-B6、A1-A4/A7、D1-D3/D5、F1、J1/J3/J4 升档并标注实现状态；
  REST 通道证伪（M009）；新增 M009-M012；附录 2 改为实现盘点。
