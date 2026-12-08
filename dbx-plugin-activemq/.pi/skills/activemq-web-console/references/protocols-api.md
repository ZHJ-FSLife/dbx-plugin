# 协议与 API 通道附录（DBX ActiveMQ 插件 Sidecar 选型依据）

> 证据档位同功能矩阵：`官方` / `第三方` / `⚠️待验证`。
> 核心结论：**ActiveMQ 自带 Web 控制台的全部能力都跑在 HTTP 上**（Jetty 8161 内嵌），
> Sidecar 只实现 HTTP 客户端即可复刻控制台；STOMP 是可选增强，不是前置条件。

## 1. 三条候选通道

| 通道 | 端口/路径 | 能覆盖矩阵哪些功能 | 证据 | 结论 |
|---|---|---|---|---|
| **HTTP REST（activemq-web servlet）** | 8161（servlet 映射，官方文档注明需配置 mapping） | C5 发送、C7 消费、C12 selector | 官方 REST doc | **主通道之一**：POST=发送、GET/DELETE=消费、one-shot consumer |
| **Jolokia（JMX-over-HTTP）** | 8161 `/api/jolokia/` ⚠️路径待实测 | 其余全部（browse/purge/move/delete/创建/统计/DSV/JSV） | ⚠️ 第三方（hawtio 内嵌常见，未获官方文档确证） | **主通道**：实现前必须在目标版本实测路径与鉴权 |
| **STOMP** | 61613 | 仅实时订阅/发送增强（H4、C5 备选） | 第三方 go-stomp/stomp | **可选**：STOMP 无 browse（见 M006），不能当浏览通道 |
| 直连 JMX/RMI | 1099 ⚠️ | 同 Jolokia | — | **不做**：Go/Rust JMX 客户端不成熟，且控制台场景 HTTP 足够 |

**选型决策表**（写实现前逐条过）：

```
功能需要"只读看消息"     → Jolokia QueueViewMBean.browse()（禁止 STOMP，M006）
功能需要"发/消费一条"    → Jolokia sendTextMessage（REST servlet 5.19.9 默认已注释禁用，见实测 R3）
功能需要"管理操作"       → Jolokia（MBean 操作，方法签名先查 Javadoc/实测 list）
目标环境无 Jolokia       → 降级：连接测试直接报错并提示开启方式（不硬试，M002）
实时投递轨迹(可选 P2)    → 追加 STOMP 长连接
```

## 1.1 实测结论（2026-12-08，ActiveMQ 5.19.9 默认配置 + 6.2.0，均已升档为「官方+实测」）

| # | 结论 | 证据 |
|---|---|---|
| R1 | Jolokia 端点 = `POST /api/jolokia/`，Basic 鉴权（默认 admin/admin）；**必须带 `Origin`/`Referer` 头**，否则 403 `Origin null is not allowed`；GET 默认被 `<http><method>post</method></http>` 拒绝 | 两版本实测；`conf/jolokia-access.xml` |
| R2 | 搜索必须带通配符：`destinationType=Queue` 返回 `[]`，`destinationType=Queue,*` 才返回结果；读属性可用同款 pattern 批量取（一次拿全队列四指标） | 两版本实测 |
| R3 | **REST MessageServlet（`/api/message/*`）在 5.19.9 `web.xml` 中被注释禁用** → C5/C7 的 REST 通道默认不可用；发送改走 Jolokia `sendTextMessage`，C7「消费一条」降级为 browse+removeMessage（非原子，UI 标注） | `webapps/api/WEB-INF/web.xml` 实测 |
| R4 | 过载操作必须写全签名：`browse()` / `browse(java.lang.String)`（selector）/ `sendTextMessage(java.lang.String)` / `sendTextMessage(java.util.Map,java.lang.String)`；裸 `browse` 报 400 overloaded | Jolokia `list` 实测 |
| R5 | `browse()` 返回 CompositeData 字段集：`JMSMessageID/JMSTimestamp(ISO8601)/JMSCorrelationID/JMSPriority/JMSExpiration/JMSDeliveryMode/JMSRedelivered/JMSDestination/JMSReplyTo/JMSType/Text` + `StringProperties/IntProperties/LongProperties/DoubleProperties/BooleanProperties/FloatProperties/ByteProperties` 分型 Map（需合并） | 5.19.9 实测 |
| R6 | Broker 属性**分版本**：5.19.9 有 `TotalManagedQueuesCount/TotalManagedTopicsCount`，无 `TotalQueuesCount`；6.2.0 有 `TotalQueuesCount/TotalTopicsCount`。统一读核心集（Uptime/MemoryPercentUsage/StorePercentUsage/…），计数属性 best-effort 二次读 | 两版本实测 |
| R7 | 目的地不存在时：`browse` 返回 `InstanceNotFoundException` → 插件降级为空列表（`exists:false`）；`sendTextMessage` 同错 → 先 `addQueue/addTopic` 再发（对齐 JMS 自动创建语义） | 5.19.9 实测 |
| R8 | 默认 `jolokia-access.xml` 禁 `terminateJVM/stop/gc/…`（J9 与 J2/J3 的 gc 实测 403），但 `read/search/browse/purge/removeMessage/moveMessageTo/sendTextMessage/addQueue/removeQueue` 均放行 | 5.19.9 实测 |
| R9 | MBean objectName 规范序为 `brokerName,destinationName,destinationType,type`（字母序）；拼接时须同序，否则批量 read 的 key 对不上 | 实测 |
| R10 | `Health` MBean（`service=Health`）返回 `CurrentStatus: Good`；`connector=clientConnectors` 存在（A6 可读） | 5.19.9 实测 |

## 2. REST servlet（官方文档证据）

- 映射关系（官方原文）："To publish a message use a HTTP POST. To consume a message use HTTP DELETE or GET."
- **⚠️ 已实测证伪（R3）**：5.19.9 默认 `web.xml` 中该 servlet 整段被注释（"will be removed entirely in a future release"）→ REST 通道默认不可用，插件不依赖它。
- **Selector**：请求头名由 `web.xml` 的 `org.apache.activemq.selectorName` 决定，默认 `activemq-selector`
  （官方 REST doc 原文）；插件改用 Jolokia `browse(selector)` 实现 C12（实测可用）。
- **One-shot consumer**：官方支持"receive a single message and then immediately close the associated consumer"
  → 对应 C7"消费一条"，天然无连接泄漏。
- ⚠️ servlet 映射路径（`/message/...` 之类）各版本/发行包不同 → 实测确认，禁止硬编码猜测路径。
- 安全提示（官方 web.xml 示例注释）："Enforce that an Origin/Referer header is present to prevent CSRF"
  → Sidecar 直连时留意该约束，浏览器直发方案还会被 CSP/HTTPS-only 权限卡死（见 SKILL 决策背景）。

## 3. Jolokia（2026-12-08 实测已完成，原待验证项升档）

- [x] 端点路径：`/api/jolokia/`（5.19.9、6.2.0 默认均确认）→ **升档 官方+实测**
- [x] 鉴权：与 web console 同 Jetty realm（Basic，`conf/jetty-realm.properties`，默认 admin/admin）；**额外要求 Origin/Referer 头** → **升档 实测**
- [x] `list` 返回的 MBean 全集：以 `list` + `search` 实测校准（见 R2/R4/R6/R9）→ **升档 实测**
- [x] browse 返回结构：见 R5 字段表 → **升档 实测**
- [x] 默认 access 文件的 deny 清单与放行项：见 R8 → **升档 实测**

已获官方 Javadoc/文档支持的 MBean 操作（方法名可信）：

| MBean | 方法 | 用途（矩阵行） |
|---|---|---|
| `QueueViewMBean` | `browse()`、`sendTextMessage(...)`、`purge`、move/remove 系列 | C1/C5/C8/C9/C10（move/remove 具体签名查 Javadoc，M005） |
| `DurableSubscriptionViewMBean` | `browse()`、`browseAsTable()`、`cursorSize()`、`destroy()` | F3/F4/F5（官方 Javadoc） |
| `JobSchedulerViewMBean` | `getAllJobs()`、`getAllJobs(start, finish)` | G1/G2（官方 Javadoc）；删除方法签名未见 → ⚠️（G4/M005） |
| `BrokerView`（JMX doc 层级） | `start`、`stop`、`resetStatistics`、`gc`、`terminateJVM` | J1/J2/J3；J9 明确不做 |
| `Health` / `PersistenceAdapter` | 健康状态、store 统计 | J4/J5 |
| Destination 层级 | 统计属性（pending/consumers/enqueued/dequeued） | B1-B4、A5 |

- MBean 名约定：✅ 实测确认 objectName 为字母序 `org.apache.activemq:brokerName=…,destinationName=…,destinationType=…,type=Broker`（R9）。

## 4. STOMP（可选增强）

- 能力：连接、SEND（发送）、SUBSCRIBE（订阅消费）、ACK/NACK。
- **不能 browse**：协议无只读窥视语义，订阅即消费（M006）。
- 客户端：Go `go-stomp/stomp`（第三方成熟）；Rust 生态较弱 → 若选 Go 模板此路顺。
- 用途限定：H4 实时告警订阅、C5 备选发送、投递轨迹（P2）。

## 5. 认证与安全（硬规则）

- web console 用户名/密码 → connection-provider 字段 `binding:"secret"`，进 Secret Store；
- 不同 broker 可能 REST 与 Jolokia 凭据分离 → 表单允许"高级：单独 Jolokia 凭据"（可选字段）；
- 凭据不进 config/Workbench context/事件/日志/Sidecar stdout（dbx-plugin-dev 硬规则 4）。

## 6. 版本差异注意（Classic 5.x vs 6.x）

- 5.x 经典控制台（JSP）与 hawtio 控制台并存于不同时期 → 导航入口名不同，**矩阵按"能力"而非"按钮位置"对齐**；
- 6.x 默认栈更新（Jetty/Jolokia 版本）→ 实测至少覆盖 5.x 一条线 + 6.x 一条线；
- Artemis 不在范围（M007）。

## 版本历史

- v0.1.0（2026-12-08）：初版；Jolokia 端点/鉴权/browse 结构列为集中待实测区。
- v0.2.0（2026-12-08）：在 5.19.9 默认配置 + 6.2.0 上完成实测，R1-R10 结论回写；REST 通道证伪（R3）、
  Origin 头必填（R1）、签名全称（R4）、分版本属性（R6）等升档；原 4 项待验证清单全部关闭。
