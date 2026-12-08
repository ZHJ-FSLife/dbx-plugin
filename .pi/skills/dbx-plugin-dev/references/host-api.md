# 前端 Host API 与能力

> 来源：官方文档「前端 Host API」及各能力小节。
> UI 在隔离 iframe 中运行，DBX 通过 `window.dbxPlugin` 提供桥接对象。不要导入 DBX 的 Vue/Tauri 模块，
> 不要假设沙箱能访问 Node.js、文件系统或网络。

## 基本用法

```js
await window.dbxPlugin.ready;                 // Host 初始化完成后再跑应用逻辑
const contributionId = window.dbxPlugin.contributionId;  // Host 选中的 contribution identity（与 context 独立）
const context = window.dbxPlugin.context;      // 当前工作台上下文（JSON 快照）
const off = window.dbxPlugin.onContext((next) => render(next));
const result = await window.dbxPlugin.invoke("objects/list", { prefix: "docs/" }, { timeoutMs: 30000 });
await window.dbxPlugin.notify("objects/changed", { count: result.items.length });
const assetUrl = await window.dbxPlugin.readAssetUrl("assets/empty-state.svg"); // 相对 ui.root
```

- 多个 workbench/result-view 共用一个 UI 入口时，用 `contributionId` 路由页面
- `readAsset` 路径相对 `ui.root`（`assets/x.svg` → 包内 `ui/assets/x.svg`）；不用时 `URL.revokeObjectURL(assetUrl)`
- 组件销毁时调用 `onContext`/`onEvent` 等返回的取消订阅函数，避免重复监听
- 调用失败以 Promise rejection 返回——展示可理解的错误并允许重试
- `request(method, params)` 调 Host API；常用内部方法 `host.getContext`、`ui.readAsset`
- 旧插件兼容：`dbx-plugin-init` 事件仍派发一次，但不应作为读取权威状态的唯一来源

## API 全表

| API | 作用 |
|-----|------|
| `ready` | 等待 Host 完成初始化 |
| `contributionId` | Host 打开的 contribution 只读 identity |
| `context` / `onContext(fn)` | 读取/监听当前工作台上下文 |
| `locale` | 当前语言（插件 UI 自行翻译） |
| `theme` | appearance 和 DBX 设计 tokens |
| `request(method, params)` | 调用 Host API |
| `invoke(method, params, { timeoutMs })` | 向自己的 Sidecar 发有响应 RPC |
| `notify(method, params)` | 向 Sidecar 发无返回通知 |
| `sendBinary(channel, data)` / `onBinary(fn)` | 二进制收发；需 `stdio-framed` + `host.binary` |
| `readAsset(path)` / `readAssetUrl(path)` | 读包内资源，不能越出资源根 |
| `openWorkbench(id, context)` | 打开本插件另一工作台；需 `host.workbench` |
| `setTitle(title)` / `getTitle()` | 页签标题（null 恢复默认）；需 `host.workbench` |
| `closeWorkbench()` | 关闭当前承载表面（tab/dock/浮动窗口），与 Ctrl/Cmd+W 同路径 |
| `executeCommand(commandId, context?)` | 执行本插件声明的命令；按声明 presentation（panel 停靠底部 / tab 开工作台）；解析 `instance_key` 的 `{{path}}` 占位符（如 `logs:{{connectionId}}` 每连接一实例）；需 `host.workbench` |
| `openFilesystem(id, context)` | 打开文件系统入口；需 `host.filesystem` |
| `getPlanCapabilities(connectionId)` | 计划能力；需 `host.plans:read` |
| `explainPlan({ connectionId, database?, schema?, sql, mode, timeoutMs? })` | 估算执行计划；需 `host.plans:read` |
| `getTableMetadata({ connectionId, database?, schema?, table })` | 窄化表结构；需 `host.schema:read` |
| `queryData({ connectionId, database?, schema?, sql, maxRows?, timeoutMs? })` | 单条只读 SQL；需 `host.data:read` |
| `getConnections()` / `connections.list()` | 脱敏连接列表；需 `host.connections:read` |
| `connections.getEditFields(id)` / `connections.openEdit({ connectionId, fields })` | 预填编辑表单；需 `host.connections:edit`，Host API 1.5 |
| `capabilities` | init 消息中的能力位（见下） |
| `ai.openConversation({ title, prompt, context, send?, mode? })` | 打开 AI 面板对话；需 `host.ai` + `capabilities.ai` |
| `ai.setRecommendations({ context, items })` / `ai.clearRecommendations()` | 推荐问题（≤5 条）；需 `host.ai` + `capabilities.aiRecommendations` |
| `onInit(fn)` / `onEvent(fn)` | 初始化/环境/后端事件；转发后端事件需 `host.events` |
| `onHostEvent(fn)` | 结构化宿主活动；需对应 `host.observe:*` + `capabilities.observations` |
| `onHostGap(fn)` | 观测总线丢弃通知 `{ skipped }`；需任一 `host.observe:*` |
| `storage` | 持久化 KV；需 `host.storage` |
| `fileTransfer` | 本地文件流式传输/下载/系统拖放（桌面端） |
| `clipboard` / `copy(text)` / `copyImage(...)` | 系统剪贴板 |
| `floating` | 桌面浮动小组件窗口 |
| `openUrl(url)` | 打开外部网址；需 `host.openUrl:...` |

## capabilities 能力位（运行时探测）

来自 init 消息：`{ downloadFile, planApi, schemaMetadataApi, dataApi, storage, ai, aiRecommendations, clipboardWrite, clipboardRead, floating, workbenchTitle, observations, connectionsApi, connectionEditApi, fileTransfer }`。

**规则**：字段缺失或 false = 当前宿主不支持该组 API → 关闭功能，不要用真实请求试探。
Manifest 的 `engines.host_api` 下限 + `capabilities.*` 运行时探测**两者都要保留**。

## 估算执行计划（Host API 1.2）

权限 `host.plans:read`；`mode` 必须是 `"estimated"`（真实执行计划不属于本 API）。

```js
if (window.dbxPlugin.capabilities.planApi) {
  const caps = await window.dbxPlugin.getPlanCapabilities(connectionId);
  if (caps.supports.estimatedPlan) {
    const plan = await window.dbxPlugin.explainPlan({
      connectionId, database, sql, mode: "estimated", timeoutMs: 15000
    });
    render(plan.rawPlan, plan.format);
  }
}
```

- `getPlanCapabilities` → `{ dbType, dbVersion?, supports: { estimatedPlan }, limits: { maxTimeoutMs, maxPlanBytes } }`
  - `estimatedPlan: false` → 禁用功能，别调 explainPlan；`dbVersion` 只在宿主已知时存在；连接必须已打开
- `explainPlan` → `{ dbType, dbVersion?, format, rawPlan, truncated, warnings }`
  - `format`: json / xml（SQL Server ShowPlanXML）/ text；warnings 可能含 `plan_not_json`、`plan_truncated`、`plan_rows_truncated`
- 边界：插件不能自己提供 EXPLAIN 文本（宿主生成）；只读目标校验拒绝多语句/DDL/DML（Oracle 例外，EXPLAIN PLAN FOR 不执行）；不涉及凭据、不返回结果集；连接必须已打开（`Connection is not open` 拒绝）

## Table Schema Metadata（Host API 1.3）

权限 `host.schema:read`：

```js
if (window.dbxPlugin.capabilities.schemaMetadataApi) {
  const md = await window.dbxPlugin.getTableMetadata({ connectionId, database, schema, table: "users" });
  // md.columns: [{ name, dataType, nullable, length?, precision?, scale?, default? }]
  // md.fieldCapabilities: { length|precision|scale|default: "supported"|"unsupported"|"unknown" }
}
```

- 不返回 comment、key/index、凭据、连接串或任意 SQL 结果；可选值无值时保持 null/省略，不伪造 0 或空串
- `database`/`schema` 可选（不可用时省略，别传空字符串）；`connectionId` 和 `table` 非空且 ≤256 字符
- 只读；连接必须已打开；无权限时宿主在请求到达 backend 前拒绝

## 只读数据查询（Host API 1.4）

权限 `host.data:read`：

```js
if (window.dbxPlugin.capabilities.dataApi) {
  const result = await window.dbxPlugin.queryData({
    connectionId, database,
    sql: "SELECT status, count(*) AS total FROM orders GROUP BY status",
    maxRows: 200,
  });
  // result: { dbType, columns: [{name,dataType}], rows: [[...]], truncated, elapsedMs }
}
```

- **按连接征求同意**：首次查询某连接弹窗；授权持久保存于「插件中心 → 已安装」可撤销；插件无法自行授权
- **只读且单条语句**：写入、DDL、`SELECT … FOR UPDATE`、多语句、切换会话库的语句（如 USE）都拒绝——用 `database` 参数
- 只用已打开连接；Redis/Mongo/搜索引擎等非 SQL 连接不提供该能力
- 上限：`maxRows` 默认 500、最多 5000；行数据序列化 ≤8 MiB；`timeoutMs` 受连接超时和 60 秒上限约束
- 撤销授权后返回以 `PLUGIN_DATA_ACCESS_NOT_GRANTED` 开头的错误

## 连接信息读取

权限 `host.connections:read`：

```js
if (window.dbxPlugin.capabilities.connectionsApi) {
  const connections = await window.dbxPlugin.getConnections();
  // 每项: { id, name, dialect/dbType, connected/isConnected, readOnly, database?, schema? }
}
```

返回列表完全脱敏：无密码、用户名、主机、端口、连接串。

## 预填已保存连接编辑表单（Host API 1.5）

权限 `host.connections:edit`（列出目标连接另需 `host.connections:read`）：

```js
if (dbxPlugin.capabilities.connectionEditApi) {
  const editable = await dbxPlugin.connections.getEditFields(selectedConnectionId);
  const fields = { name: "报表只读副本" };
  if (editable.some(({ key }) => key === "port")) fields.port = 15432;
  await dbxPlugin.connections.openEdit({ connectionId: selectedConnectionId, fields });
}
```

- `getEditFields` 返回字段描述：文本/主机/颜色/密码字段有 key/type/maxLength/allowEmpty；整数字段有 min/max
- 所有已保存连接草稿支持 name/note/color；MySQL、PostgreSQL、SQL Server、Redshift、ClickHouse、普通 MongoDB 还支持 host/port/database/username/password；Redis 允许用户名密码（独立模式另有主机端口）
- 运行时查询可用字段；驱动、连接标识、本地路径、原始连接串、传输层、TLS、凭证存储策略由 DBX 管理
- `openEdit` 按目标连接校验补丁后打开表单；`{ opened: true }` 仅表示已打开，用户需确认保存；关闭表单丢弃草稿；已有编辑器打开时拒绝

## 系统剪贴板

沙箱 opaque origin，`navigator.clipboard` 不可用，宿主桥接：

- **写**（无权限门控）：`dbxPlugin.copy(text)` / `dbxPlugin.clipboard.writeText(text)`
- **读**（需 `host.clipboard:read`，Host API 1.3）：`dbxPlugin.clipboard.readText()`，先查 `capabilities.clipboardRead`
- 读被拒（缺权限/Web 宿主）时 Promise reject——优雅降级（回落键盘粘贴），不要让交互失败
- **复制图片**：`dbxPlugin.copyImage({ contentType: "image/png" }, data)`，data 可为 ArrayBuffer/Uint8Array/无前缀 Base64；先查 `capabilities.clipboardImageWrite`
  - 仅 PNG；编码 ≤18 MiB（Base64 ≤24 MiB）；像素 ≤16,777,216；宿主按 PNG 头校验尺寸
  - 不新增 manifest 权限、不授予读取权限；在用户点击时调用，不要后台自动覆盖剪贴板

```js
await window.dbxPlugin.ready;
const canRead = !!window.dbxPlugin.capabilities.clipboardRead;
async function pasteFromClipboard() {
  if (!canRead) return null;
  try { return await window.dbxPlugin.clipboard.readText(); } catch { return null; }
}
```

## 文件传输与系统拖放（桌面端）

```js
const fileTransfer = window.dbxPlugin.fileTransfer;
if (!fileTransfer) { /* Web 宿主：回退 <input type="file"> + sidecar 落盘 */ }

// 上传：原生对话框选文件 → 分块推给自己的 sidecar
const { files } = await fileTransfer.pick({ multiple: true });
for (const file of files) {
  let offset = 0;
  for (;;) {
    const chunk = await fileTransfer.read(file.handleId, offset, 256 * 1024);
    await uploadChunk(file.name, offset, chunk.dataBase64);
    if (chunk.eof) break;
    offset += chunk.length;
  }
  await fileTransfer.cancel(file.handleId);
}

// 下载：保存对话框 + 分块写入 + finish 落盘
const target = await fileTransfer.beginSave({ name: "export.csv", size });
await fileTransfer.write(target.handleId, 0, bytes);
await fileTransfer.finish(target.handleId);

// 系统拖放（仅桌面端）
const offDrop = fileTransfer.onDrop((files) => uploadAll(files));
const offDrag = fileTransfer.onDragState((active) => showDropOverlay(active));
```

| API | 用途 |
|-----|------|
| `pick({ multiple })` | 原生打开对话框；返回读句柄 `{ handleId, name, size, contentType }` |
| `read(handleId, offset, length?)` | 流式读分块 `{ dataBase64, length, eof }` |
| `beginSave({ name, contentType?, size? })` | 保存对话框 + 写句柄 `{ handleId, chunkBytes }`；取消返回 null |
| `write(handleId, offset, data)` | 写分块（binary transfer 或 base64）→ `{ written, nextOffset }` |
| `finish(handleId)` / `cancel(handleId)` | 冲洗关闭写句柄 / 丢弃句柄 |
| `onDrop(fn)` | 拖入文件以读句柄送达；文件夹展开（跳过 `.git` 等点开头）；每文件带 `relativePath`；签名 `(files, { dropId, truncated, position })`；truncated 表示 2000 文件或 8 层深度截断 |
| `onDragState(fn)` | 拖拽是否悬在上方；签名 `(active, position)` |

- 用 `capabilities.fileTransfer`（pick、beginSave、read、drop、folderExpansion）做能力探测，不靠试调用
- 网页端：pick 回退浏览器选择器、beginSave 回退内存缓冲+浏览器下载、onDrop/onDragState 不触发、无 relativePath
- onDrop 只在落点位于本插件工作台区域内触发

## 持久化 UI 状态（host.storage）

沙箱 `localStorage` 抛错；UI 状态用 `storage`（需 `host.storage` + `capabilities.storage` 双探测）：

```js
if (window.dbxPlugin.capabilities.storage) {
  const storage = window.dbxPlugin.storage;
  await storage.set("layout", { sidebar: "collapsed", sort: "name" });
  const layout = await storage.get("layout");   // 未设置返回 null
  await storage.delete("layout");
}
```

- 键 ≤256 字符；单值序列化 ≤256 KiB；整库 ≤1 MiB——这是 UI 状态存储，不是数据落盘通道
- 数据在插件自己的 `plugin-data/<id>` 目录，升级/卸载后保留
- 大批量数据、缓存、Sidecar 产物放 Sidecar 数据目录（`DBX_PLUGIN_DATA_DIR`）

## 宿主观测事件（host.observe:*）

```js
const unsubscribe = window.dbxPlugin.onHostEvent((event) => {
  // event: { id, tsMs, kind, connectionId?, database?, payload }
  if (event.kind === "query.finished") console.log(event.payload);
});
const stopGaps = window.dbxPlugin.onHostGap(({ skipped }) => { /* 显式丢弃通知 */ });
```

- 先查 `capabilities.observations`；旧宿主安装时也会拒绝未知权限
- 事件类别与权限对应：查询 `query.started/finished/message`；连接 `connection.opened/open_failed/closed/liveness_lost/idle_closed`；AI `ai.turn_started/.../agent_finished/error`；传输 `transfer.progress`；插件 `plugin.activated/activate_failed/status_changed/stopped`
- `id` 只用于排序去重，**不能用来判断丢事件**（按权限过滤，缺口正常）；真丢事件只看 `onHostGap`
- 批量路径：一个 `query.started` + 一个 `scope:"batch"` 终态 `query.finished`（`batchComplete: true`）；用 `scope` 区分而非事件名
- SQL 文本/工具参数/AI 内容等上限 16 KiB，截断字段带 `<field>Truncated: true`；超预算载荷替换为 `{ truncated: true, reason: "payload_too_large" }`
- `ai.text_delta`/`ai.reasoning_delta` 只投递工作台 UI；sidecar 从 `ai.agent_finished.text` 持久化最终回答
- Sidecar 收到无 id 的 JSON-RPC 通知 `host/observation` / `host/observation_gap`；观测不会自行激活插件；处理要轻量，持久化异步执行

## 在 DBX AI 中分析插件数据（host.ai）

### Workbench 默认推荐问题

```json
{
  "type": "workbench", "id": "com.example.files.main", "label": "Files",
  "ai": {
    "recommendations": [
      { "id": "health", "label": "检查 {{resource.name}} 健康状态",
        "prompt": "分析 {{resource.kind}}/{{resource.name}} 的健康状态和风险", "order": 10 }
    ]
  }
}
```

- 占位符从 Workbench context 读取（对象属性/数组下标）；无法解析则该条隐藏；`__proto__`/`prototype`/`constructor` 路径拒绝；最多 5 条
- 运行时覆盖（空数组清空）：

```js
function updateRecommendations(resource) {
  if (!dbxPlugin.capabilities.aiRecommendations) return;
  return dbxPlugin.ai.setRecommendations({
    context: { resource },
    items: [{ id: "health", label: `检查 ${resource.name} 健康状态`, prompt: "…", order: 10 }],
  });
}
await dbxPlugin.ai.clearRecommendations();
```

### 直接打开 Ask/Agent 对话

```js
await dbxPlugin.ai.openConversation({
  title: "Watchlist analysis",
  prompt: "Compare the current quotes and explain risks and missing data.",
  context: { connectionId, resource: { kind: "watchlist", name: "primary" }, dataTimestamp },
  mode: "agent",   // 默认 "ask"（宿主复制 JSON 快照）；"agent" 用实时插件工具
  send: true,
});
```

- `title` ≤200 字符；`prompt` ≤32000 字符；`context` 纯 JSON 对象 ≤2 MiB
- Agent 只能用宿主为该插件连接公开的工具；插件收不到模型回复/配置，也不能借此获得数据库执行能力

## 浮动窗口（capabilities.floating，桌面宿主）

```js
if (window.dbxPlugin.capabilities.floating) {
  const { windowId } = await window.dbxPlugin.floating.open({
    contributionId: "capsule", title: "Now playing",
    width: 260, height: 60, context: { queueId: currentQueueId },
  });
}
// 小组件内部（context.surface === "window"）拖动：
grip.addEventListener("pointermove", async (event) => {
  if (dragging || Math.hypot(event.clientX - downX, event.clientY - downY) < 4) return;
  dragging = true;
  await window.dbxPlugin.floating.beginDrag();   // 越过阈值后交给宿主移动窗口
});
grip.addEventListener("pointerup", async () => {
  if (!dragging) return;
  dragging = false;
  await window.dbxPlugin.floating.endDrag();     // 吸附并记住位置
});
```

| API | 作用 |
|-----|------|
| `floating.open(options)` | 为本插件某 workbench contribution 开/前置浮动窗口；options: contributionId（必填）、title、width/height（逻辑像素）、x/y（物理像素）、alwaysOnTop（默认 true）、skipTaskbar（默认 true）、resizable（默认 false）、context → `{ windowId, reused }`；需 `host.workbench` |
| `floating.close(contributionId?)` | 关闭（省略 id 关本插件全部） |
| `floating.beginDrag()` / `floating.endDrag({ snap? })` | 交给宿主拖动循环 / 结束（默认吸附边缘停靠），返回最终矩形 |
| `floating.setSize(width, height)` | 逻辑像素调大小（宿主夹到上下限） |

规则：
- 一个 (插件, contribution) 只有一个窗口，`floating.open` 幂等（重复调用前置）
- 窗口不透明（无逐像素透明）；位置跨重启保留，显示器拔掉后退化为默认位置
- 小组件发起的 openWorkbench/openFilesystem 会在主窗口打开；`executeCommand` 在此表面不提供
- 几何调用只在浮动窗口内部有效；组件是完整工作台实例——共享状态走 sidecar/storage
- `context.surface === "window"`；`workbenchId` 为窗口 id

## 主题、布局与静态资源

```css
body { margin: 0; background: var(--color-background, #fff); color: var(--color-foreground, #18181b); }
button { background: var(--color-primary, #2563eb); color: var(--color-primary-foreground, #fff); cursor: pointer; }
```

```js
window.addEventListener("dbx-plugin-env", (e) => { /* 语言/主题变化 */ });
```

- 主题 tokens 注入文档根元素并更新 `data-dbx-theme`；自定义组件库（含 shadcn-svelte）用这些变量，不依赖父页 CSS 穿透 iframe
- env 消息 theme 结构 `{ appearance, tokens, editor? }`；`appearance`: light/dark；tokens 扫 `--color-*`、`--radius-*`、`--font-*`
- 不投递：UI 缩放（插件自管）、数据网格字体/`--dbx-*`（DB 域）
- `theme.editor.fontSize` 可当默认字号消费；字体族变更走主题修订号，字号/语法主题走显式监听，实时推送无需刷新
- DBX 提供轻量 `dbx-btn`、`dbx-input` 样式，但开发宿主不模拟完整组件 kit
