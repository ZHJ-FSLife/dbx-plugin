# 原生 Sidecar 与 RPC、AI 工具

> 来源：官方文档「原生 Sidecar 和 RPC」「为 DBX AI 助手提供工具」「有状态工具的生命周期与失败语义」。

## 什么时候需要 Sidecar

只有浏览器沙箱无法完成的能力才需要原生后端：S3/SSH 协议、系统凭据、长连接、高性能计算。
**Sidecar 不是操作系统沙箱**，会以当前用户权限运行。

- Rust 和 Go SDK 都实现 **Sidecar Protocol v1**
- Rust SDK 支持 JSONL + framed transport；**Go SDK 当前只支持 JSONL**（不要仅改 manifest transport 就以为 Go 具备二进制帧能力）
- 纯前端插件不需要 Rust/Go；原生编译环境只用于构建插件自己的 Sidecar

## JSON-RPC 协议

```json
{"jsonrpc":"2.0","id":1,"method":"plugin/initialize","params":{"host":{"protocolVersions":[1]}}}
{"jsonrpc":"2.0","id":2,"method":"objects/list","params":{"prefix":"docs/"}}
```

- 响应必须用**相同 id**；成功 `result`，失败 JSON-RPC error
- 初始化响应至少含 `protocolVersion`、`capabilities`、`plugin: { id, version }`；**id 和 version 必须与 Manifest 一致**，协议必须在双方支持范围内，否则报 `Sidecar identity or protocol does not match manifest`（DBX 桌面宿主的对应报错是 `Plugin 'x' initialization failed: Plugin backend identity 'x/v' does not match manifest 'x/v'`）。**Go 侧注意**：CLI 的 `go build` 只有 `-trimpath`，不注入版本（Rust 侧可用 `env!("CARGO_PKG_VERSION")`），硬编码 `Metadata.Version` 会在 bump manifest 后被拒载——启动时读包内 manifest.json（本仓库 `backend/version.go`，单测守护）
- 初始化 `capabilities` 描述后端能力，≠ Manifest 的 Host 权限列表

### Sidecar 约束

1. **stdout 只能输出协议消息，日志写 stderr**
2. 请求 ID 必须支持并发关联
3. 连接和断开应幂等
4. 长任务设计超时、取消和分块确认
5. 不要在事件、context 或错误消息中泄露 Secret

### 数据目录

- 每个 Sidecar 启动时带 `DBX_PLUGIN_DATA_DIR` 环境变量 → `plugin-data/<id>`（与安装包目录平级），版本升级/卸载后保留，所有 Sidecar 运行共享
- 缓存、Token、后端管理的数据库放这里；**首次写入前需自行创建目录**（宿主不预创建）
- Go SDK：`dbxpluginsdk.DataDir()` / `EnsureDataDir()`
- 工作台 UI 的小体量持久化走 `host.storage`，不要直接读写这些文件

## Rust SDK 示例

```rust
use dbx_plugin_sdk::{PluginEmitter, PluginError, PluginHandler, PluginMetadata, PluginServer, RequestContext};
use serde_json::{json, Value};

struct Plugin;

impl PluginHandler for Plugin {
    fn handle(&self, _context: RequestContext, method: &str, _params: Value, _emitter: &PluginEmitter) -> Result<Value, PluginError> {
        match method {
            "example/ping" => Ok(json!({ "ok": true })),
            _ => Err(PluginError::method_not_found(method)),
        }
    }
}

fn main() -> std::io::Result<()> {
    let metadata = PluginMetadata::new("com.example.files", env!("CARGO_PKG_VERSION"));
    PluginServer::new(metadata, Plugin).serve()
}
```

- 替换 Rust 模板的 `backend/src/main.rs`；**Cargo 包版本必须与 Manifest 一致**
- 相关 Rust API：`dbx_plugin_sdk::host_client()`、`HostClient::supports("host/requestUserInput")`、`HostClient::request_user_input(&UserInputPrompt::secret("Verification code"))`

## Go SDK 示例

模板生成的入口使用 `dbxpluginsdk.NewServer(metadata, handler).Serve()`（JSONL）。

## 前端 ↔ Sidecar 通信

```js
await window.dbxPlugin.ready;
const result = await window.dbxPlugin.invoke("objects/list", { prefix: "docs/" }, { timeoutMs: 30000 });
await window.dbxPlugin.notify("objects/changed", { count: result.items.length });
// 二进制：需 stdio-framed + host.binary
window.dbxPlugin.sendBinary(channel, data);
window.dbxPlugin.onBinary((data) => { /* ... */ });
```

- `invoke` = 有响应 RPC；`notify` = 无返回通知；自定义方法（如 `objects/list`、`objects/changed`）需由插件后端实现
- 转发后端事件到 UI 需要 `host.events`（`onEvent`）

## 为 DBX AI 助手提供工具（MCP）

带原生后端的插件可暴露工具，供 DBX 内置 AI 助手在 Agent 模式下调用。Sidecar 实现两个方法：

### `mcp/tools`

返回 MCP 工具格式：

```json
{ "tools": [ { "name": "...", "description": "...", "inputSchema": { }, "annotations": { "readOnlyHint": true } } ] }
```

- DBX 传入正在绑定的 `{ "connectionId" }`，插件可据此在只读连接上隐藏写工具

### `mcp/call`

入参 `{ "tool", "arguments", "lifecycle }`；`lifecycle` 与已打开连接的 `connection/connect` 载荷相同（凭据由宿主解析、端点已过 SSH/代理层）——**工具参数里永远不需要密钥**。
返回 MCP CallToolResult：`{ "content": [{ "type": "text", "text": "..." }], "isError": false }`。

### 宿主侧规则

1. **显式加入、可撤销**：仅安装不暴露任何东西；用户需在「插件中心 → 已安装 → 内置 AI 工具」开启。manifest 的 mcp 贡献声明 `ai_tools: false` 可让插件即使被开启也不进该面
2. **只用已打开且已附加到会话的连接**：输入框「插件工具」控件勾选；连接由 DBX 绑定，schema 中去掉 connectionId/connectionName；若插件 schema 声明 connectionId，宿主在转发参数中注入；多连接时模型通过 `dbx_connection` 参数选择
3. **默认需要确认**：只有 `annotations: { readOnlyHint: true }` 的工具直接执行；其他暂停并向用户展示完整参数（5 分钟未响应视为拒绝）。MCP 标注不能替代插件自身安全规则
4. **可移植 schema**：工具以 `<前缀>__<工具名>` 暴露（如 `ssh__ssh_exec`）；schema 收敛为通用子集（type/description/properties/required/items/字符串 enum/数值长度元素数量边界）；参数名只用字母、数字、下划线
5. **结果有上限**：单次调用 120 秒超时；结果交给模型前压缩。长任务作为后台任务启动并返回句柄，不要阻塞
6. 工具输出被视为**不可信数据**：返回事实而非指令，不要回显密钥

### 外部 MCP 面

同样工具出现在外部 dbx MCP 服务器（Claude Code、Cursor 等），名称 `dbx_<前缀>__<工具名>`：
- manifest 的 mcp 贡献声明 `external_tools: true` 才暴露
- 受全局 MCP 设置（工具白名单 + 连接白名单）约束，绑定插件已保存的连接
- 连接选择参数为 `dbx_connection`

### 有状态工具的生命周期与失败语义

- **发现只描述，显式调用才执行**：`mcp/tools` 不应创建监听器、连数据库或注入故障；宿主可能为发现工具启动 Sidecar，不代表允许启动实际工作负载。管理会话用明确的 start/stop 工具，限制会话数量/时长/清理时间；不要把生命周期变更标为只读
- **执行时检查策略**：`mcp/call` 执行前验证宿主绑定的连接身份与本次调用可用的策略；发现阶段隐藏写工具不能代替授权；MCP 标注不授予额外权限
- **如实报告不确定结果**：如 PostgreSQL COMMIT 已转发后超时/断连，不能证明回滚——除非独立检查确认，否则报告结果为 **unknown**，不要自动重试可能已提交的写操作

## 验证要点

- Sidecar 启动后先核对 `plugin/initialize` 的 id/version/protocolVersion 与 manifest 一致
- `plugin.activated` / `plugin.activate_failed` / `plugin.stopped` 事件可用于观测（对应 `host.observe:plugins`）
- 超过投递时限无响应的 sidecar 会被停止并发出 `plugin.stopped`（写了一半的 JSONL 帧会破坏 RPC 流）
