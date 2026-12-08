# Manifest、权限与 Contributions

> 来源：官方文档「Manifest 完整说明」「engines、权限和入口」「Connection Provider」「其他 Contributions」「文件系统协议」「国际化」「Workbench 上下文契约」。
> Schema：`plugins/manifest.schema.json`（https://raw.githubusercontent.com/t8y2/dbx/main/plugins/manifest.schema.json）。

## manifest.json 规则

- 必须位于插件**包根目录**；Manifest v1 **不接受未声明字段**
- 路径相对包根：不能以 `/` 开头、不能含 `..`、反斜杠或重复斜杠
- `ui.entry` 必须在 `ui.root` 内（root 为 `ui` 时入口写 `ui/index.html`，不是 `index.html`）
- `signingKeyId` 属商店 artifact metadata，**不是** Manifest 字段
- `id` 全局稳定，仅小写字母/数字/`.`/`_`/`-`（如 `io.github.example.files`），发布后不可改
- `version` 为语义化版本（可带 prerelease/build），同 ID 同版本正式包不可覆盖
- `publisher` 首次上架后保持不变

## 最小纯前端 Manifest

```json
{
  "$schema": "https://raw.githubusercontent.com/t8y2/dbx/main/plugins/manifest.schema.json",
  "manifest_version": 1,
  "id": "com.example.files",
  "name": "Example Files",
  "version": "0.1.0",
  "publisher": "example",
  "description": "Browse files from an example service.",
  "icon": "assets/plugin.svg",
  "source": "https://github.com/example/dbx-plugin-files",
  "homepage": "https://github.com/example/dbx-plugin-files",
  "engines": { "host_api": "1" },
  "permissions": [],
  "entrypoints": { "ui": { "root": "ui", "entry": "ui/index.html" } },
  "contributions": [
    { "type": "workbench", "id": "com.example.files.main", "label": "Files", "icon": "assets/plugin.svg" }
  ]
}
```

## 字段表

| 字段 | 必需 | 说明 |
|------|------|------|
| `$schema` | 否 | 编辑器用 JSON Schema 地址，不参与身份校验 |
| `manifest_version` | 是 | 必须为数字 1 |
| `id` | 是 | 全局稳定 ID，发布后不可改 |
| `name` | 是 | 默认显示名称 |
| `icon` | 否 | 包内相对路径图标，推荐 SVG/PNG |
| `version` | 是 | major.minor.patch 语义化版本 |
| `publisher` | 是 | 发布者标识，首次上架后不变 |
| `description` | 否 | 插件说明 |
| `source` | 否 | 源码仓库 HTTPS 地址 |
| `homepage` | 否 | 项目主页/文档/支持地址 |
| `engines` | 是 | 运行时兼容范围，至少含 `host_api` |
| `permissions` | 否 | 最小权限集合 |
| `entrypoints` | 否 | UI 和原生 Sidecar 入口 |
| `contributions` | 否 | 连接、工作台、文件系统、右键菜单、结果视图、命令/菜单、MCP 工具面 |
| `localizations` | 否 | 按 locale 覆盖名称/说明/贡献点/字段/动作文案 |

## engines、权限与入口示例

```json
{
  "engines": { "dbx": ">=0.6.0", "host_api": "1" },
  "permissions": [
    "host.workbench", "host.events", "host.filesystem", "host.binary",
    "host.plans:read", "host.schema:read", "host.storage",
    "host.clipboard:read", "host.data:read", "host.connections:read",
    "host.network:https://s3.example.com:443"
  ],
  "entrypoints": {
    "ui": { "root": "ui", "entry": "ui/index.html" },
    "backend": {
      "protocol_versions": [1],
      "transport": "stdio-jsonl",
      "executable": "bin/linux-x64/backend"
    }
  }
}
```

- `engines.dbx` 可选；`engines.host_api` **必需**（版本范围是兼容下限，如 `"^1.2"`）
- `backend.transport` 默认 `stdio-jsonl`；需二进制帧用 `stdio-framed` 并同时声明 `host.binary`
- `backend.executable`、`ui.root`、`ui.entry` 必须指向包内文件；带原生后端的包必须为每个目标平台提供可执行文件

## permissions 权限全清单

| 权限 | 能力 | 备注 / Host API 版本 |
|------|------|----------------------|
| `host.workbench` | 打开另一个工作台、setTitle/getTitle、executeCommand、floating | |
| `host.events` | 接收宿主/后端事件（onEvent 转发） | |
| `host.filesystem` | 文件系统入口（openFilesystem） | |
| `host.binary` | 二进制通道 sendBinary/onBinary | 配合 `stdio-framed` |
| `host.plans:read` | explainPlan / getPlanCapabilities | 只读估算计划，Host API 1.2；唯一计划类权限 |
| `host.schema:read` | getTableMetadata 窄化表结构 | Host API 1.3；不授予任意 SQL/写入/重连 |
| `host.storage` | 插件独享持久化 KV（storage.get/set/delete） | 单值 256 KiB、整库 1 MiB |
| `host.clipboard:read` | 读系统剪贴板 | Host API 1.3；写剪贴板不需要权限 |
| `host.data:read` | queryData 执行单条只读 SQL | Host API 1.4；每连接需用户同意 |
| `host.connections:read` | getConnections / connections.list | 返回脱敏连接列表 |
| `host.connections:edit` | connections.getEditFields / openEdit | Host API 1.5；预填编辑表单，用户确认保存 |
| `host.ai` | ai.openConversation / ai.setRecommendations | 旧宿主安装会失败→按可选能力处理，用 capabilities.ai 判断 |
| `host.observe:queries` / `:connections` / `:ai` / `:transfers` / `:plugins` | onHostEvent 订阅结构化宿主活动 | 每权限对应一类事件；queries/ai 为敏感权限 |
| `host.network:https://host[:port]` | 浏览器可访问的 HTTPS origin，加入 CSP connect-src | 最多 64 个；无路径/通配符/Token；非 Sidecar 防火墙 |
| `host.openUrl:http(s)://host[:port]` | 请求打开外部网址 | 最多 8 个精确 origin；每次需用户确认 |

**权限原则**：只声明实际调用的；能力探测读 `dbxPlugin.capabilities.*`，不要用真实请求试探。

### 打开外部网址

```json
"permissions": ["host.openUrl:https://dbxio.com"]
```

```js
if (window.dbxPlugin.capabilities?.openUrl) {
  const { opened } = await window.dbxPlugin.openUrl("https://dbxio.com/cn/docs/plugins");
}
```

- 每次请求 DBX 显示插件名和完整网址，用户确认才打开；取消返回 `{ opened: false }`
- 只接受无用户名/密码的 HTTP/HTTPS URL，≤4096 字符；不支持 `javascript:`、`file:` 等
- `opened: true` 表示已发起打开，不代表页面加载成功

## Connection Provider

连接 Provider 声明连接表单，DBX 负责渲染表单和保存生命周期；插件只处理自己的连接协议。

```json
{
  "type": "connection-provider",
  "id": "com.example.files.connection",
  "label": "Example Service",
  "icon": "assets/connection.svg",
  "database_type": "example-files",
  "description": "Connect to an Example Service.",
  "fields": [
    { "key": "display_name", "label": "Name", "type": "text", "binding": "name", "required": true },
    { "key": "endpoint", "label": "Endpoint", "type": "text", "binding": "host", "required": true },
    { "key": "port", "label": "Port", "type": "number", "binding": "port", "default": 443 },
    { "key": "region", "label": "Region", "type": "radio",
      "options": [ { "label": "US", "value": "us" }, { "label": "EU", "value": "eu" } ],
      "binding": "config" },
    { "key": "token", "label": "Access token", "type": "password", "binding": "secret", "required": true }
  ],
  "workbench": "com.example.files.main",
  "capabilities": ["test", "connect", "disconnect"],
  "actions": [
    { "id": "refresh", "label": "Refresh metadata", "variant": "outline",
      "when": "edit", "requires_valid_form": true, "timeout_ms": 30000 }
  ]
}
```

- 字段类型：`text`、`password`、`number`、`boolean`、`select`、`radio`、`textarea`；select/radio 必须提供非空 `options`（label + 字符串 value）
- `binding`：`config`→外部配置；`secret`→Secret Store；`name/host/port/username/password/database`→标准连接字段；省略 binding 的 password 默认按 secret 处理
- `binding: "port"` 必须用 number 类型
- `database_type` 是插件自定义标识，不给 DBX 内置枚举加成员
- **不要把密码、Token 或私钥放进 config、Workbench context、事件或日志**

### 条件显隐/条件必填

`visible_when` 与 `required_when` 接受单条子句 `{ "field": "mode", "one_of": ["custom"] }`（按字符串比较，`[false]` 与 `["false"]` 都能匹配布尔 false），用 `all_of` / `any_of` / `not` 组合：

```json
{
  "key": "sudo_command", "label": "Sudo command", "type": "text",
  "visible_when": {
    "all_of": [
      { "field": "sudo_source", "one_of": ["custom"] },
      { "field": "read_only", "one_of": [false] }
    ]
  }
}
```

- 条件级联：引用字段自身隐藏时该子句不参与判定；未填写/空值永不命中
- 组合树最多 8 层、64 个节点；DBX 在对话框与保存/测试/连接校验中用同一套求值

### 文件选择 picker

text/password/textarea 字段可声明本机文件选择：

```json
{
  "key": "private_key_path", "label": "Private key path", "type": "text",
  "binding": "config",
  "picker": { "kind": "file", "accept": [".pem", ".key"], "content_field": "private_key" }
}
```

- 桌面端：系统文件选择器写回绝对路径（Sidecar 同机可自行读取）
- 网页端：变为上传，DBX 读文件内容写入 `content_field` 兄弟字段并清空路径字段；两者互相清除
- `kind` 还支持 `directory`（仅桌面端）；`accept` 最多 16 条扩展名/MIME；上传上限 1 MiB

### 连接生命周期 RPC

- 固定方法：`connection/test`、`connection/connect`、`connection/disconnect`；自定义表单动作用 `connection/action`（额外含 `action: { id }`）
- 后端用 `connection.id` 保存会话，用 `runtime.host`/`runtime.port` 连接 DBX 隧道/代理转换后的端点
- 仅在后端生命周期请求中接收补齐 Secret 的连接；前端通过 `connectionId` 使用已建立会话
- 连接中需用户输入（验证码/主机密钥/账号选择）→ Host API 1.1 的 `host/requestUserInput`（JSON-RPC，插件用字符串 id）：
  - 返回 `{ action: "submit", value }` / `{ action: "cancel" }` / `{ action: "timeout" }`；只有 submit 带值
  - 错误码：`-32001` 无 UI（headless）、`-32602` 参数非法、`-32601` 宿主不支持——都要优雅降级
  - 调用前确认 `plugin/initialize` 通告 hostApiVersion ≥ 1.1.0（或 `host.features` 含该方法）
  - Rust SDK：`HostClient::supports("host/requestUserInput")`、`request_user_input(&UserInputPrompt::secret(...))`
- 动作 `when`：`always`/`create`/`edit`；`variant`：`default`/`outline`/`secondary`/`destructive`/`ghost`；`timeout_ms` 1–120000
- 返回 `{ success: true, message, fieldValues: { "port": 443 } }` 可更新已声明字段；`success: false` 表示失败
- 多端点协议（Kafka advertised.listeners 等）在贡献点声明 `proxy_route`：payload 下发 SOCKS5 路由（`runtime.proxy`），插件逐个广播端点拨号；代理凭据与 Secret 同通道，不得记日志

## 其他 Contributions

| 类型 | 必需字段 | 用途 |
|------|----------|------|
| `workbench` | type, id, label | 注册可从侧边栏/插件入口打开的工作台 |
| `filesystem-provider` | type, id, label, schemes | 注册虚拟文件系统；root_uri 如 `s3://bucket`；能力可选 read/write/delete/rename/mkdir |
| `context-menu` | type, id, label, `menu`: `connection`/`table`/`routine`，可选 action | 向连接/table/存储过程右键菜单加后端动作或打开 Workbench |
| `result-view` | type, id, label | 注册查询或任务结果视图 |

规则：
- 插件内通过 id 互相引用：Connection Provider 的 `workbench` 必须指向已声明工作台；图标优先 Contribution 的 icon，缺失回退插件级 icon
- `menu: "table"` 只在用户对 Sidebar Tree 具体 table 节点右键时生效
- 未声明 `action` 的旧式 context-menu → 通过 backend entrypoint 调用 `contextMenu/<contribution-id>`，传 `{ table: { connectionId, database?, schema?, table } }`（仅对象 identity，无凭据）；返回 `{ message }` 显示为 toast
- 声明式 action 由 Host 直接处理（不调 sidecar）：

```json
{
  "type": "context-menu", "id": "vendor.example.generate", "label": "生成测试数据",
  "menu": "table",
  "action": { "type": "open-workbench", "workbench": "vendor.example.main" }
}
```

- `action.workbench` 必须是同一 manifest 已声明的 workbench；再次打开同一 Workbench 会用最新 invocation context 刷新
- invocation context：`menu:"table"` 传 TableContext；`menu:"routine"` 传 RoutineContext（connectionId、routine、routineType、可选 database/schema/packageName/dbType）；`menu:"connection"` 传非敏感 connection summary（id、dbType、name、database）——均不含 host/port/username/password/连接串
- 自定义文件浏览器应使用 workbench；只有想用 DBX 通用文件管理器才选 filesystem_provider（同时声明两者时默认打开工作台）
- SDK 初始化后通过 `dbxPlugin.contributionId` 暴露 Host 选中的 contribution id，单个 UI 入口可服务多个工作台/结果视图

## 文件系统协议（backend 方法）

使用通用文件管理器时后端实现以下方法（自定义工作台也可自行 RPC 调用，但声明 Contribution ≠ 已实现业务逻辑）：

| 方法 | 参数 | 返回 |
|------|------|------|
| `filesystem/list` | providerId、可选 connectionId、uri、可选 cursor、limit | `{ entries, nextCursor? }` |
| `filesystem/read` | 同上身份字段、uri、maxBytes | `{ dataBase64, contentType?, truncated, etag? }` |
| `filesystem/write` | uri、dataBase64、create、overwrite、可选 etag（需声明 write） | `{ success, message?, entry? }` |
| `filesystem/createDirectory` | uri（需声明 mkdir） | 同上 |
| `filesystem/delete` | uri、recursive（需声明 delete） | 同上 |
| `filesystem/rename` | sourceUri、targetUri、overwrite（需声明 rename） | 同上 |

- 目录项：`name`（单个文件名，不能含 `/` `\` 或为 `./..`）、完整 `uri`、`kind`（file/directory/symlink/other）、可选 size/modifiedAt/contentType
- 最后一页省略 nextCursor，不要返回已使用的 cursor
- 图片预览返回实际 MIME 和 base64；内联读写限制 4 MiB；大文件用分块与进度/取消协议

## 国际化（localizations）

key 用 `zh-CN`、`en` 等 locale；可覆盖插件名称、说明及每个 Contribution 的 label/description/字段/动作文案；**不翻译插件 UI 自己的文本**：

```json
{
  "localizations": {
    "zh-CN": {
      "name": "示例文件",
      "contributions": {
        "com.example.files.connection": {
          "label": "示例服务",
          "fields": { "token": { "label": "访问令牌" } }
        }
      }
    }
  }
}
```

## Workbench 上下文契约

- 上下文跨 DBX/插件边界时是 **JSON 数据快照**；宿主递归移除 Vue 响应式包装并发送独立副本
- 可含：null、布尔、有限数字、字符串、数组、普通对象；`undefined` 字段省略、数组内 undefined 转 null
- **拒绝**：Date、Map、Set、Symbol、BigInt、非有限数字、循环引用、自定义 class 实例（返回错误）
- UTF-8 编码后上限 **2 MiB**
- `binding:"config"` 字段存 external_config；`binding:"secret"` 存 Secret Store；external_config 在新建/编辑/保存/重连流程中保留
- 宿主为每个上下文写入三个保留字段：`workbenchId`（稳定实例 id）、`restored`、`surface`（`"tab"` 主多标签 / `"dock"` 底部面板 / `"window"` 桌面浮动窗口）；未知取值按 `"tab"` 退化
- 同一 contribution 可同时开在多个 surface，各自独立上下文和生命周期；共享状态必须走 sidecar 或 storage
