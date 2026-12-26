---
name: dbx-plugin-dev
description: |
  DBX 插件开发全流程指引（基于官方文档 dbxio.com/cn/docs/plugin-development 整理）。
  Make sure to use this skill whenever the user mentions "dbx插件"、"开发dbx插件"、"dbx plugin"、
  "manifest.json"、"dbxp"、"dbx-plugin create/package/dev"、"插件上架/发布到dbx商店"、
  "Host API"、"Sidecar"、"connection-provider"、"workbench 贡献点"、"dbx-store 候选PR"，
  or is creating, debugging, packaging or publishing a DBX plugin in this directory.
  Do NOT use for: DBX 本体使用与 SQL 查询（用 dbx-mcp skill）、SSH 操作（用 dbx-ssh-mcp skill）、
  修改 DBX Host/SDK 源码本身（那是 t8y2/dbx 仓库的贡献流程）。
when_to_use: |
  在 D:\home\code\dbx-plugin 下开发 DBX 插件的任何阶段：新建工程、写 manifest、
  接 Host API、写 Sidecar、本地调试、打包 .dbxp、发布到官方商店。
---

# DBX 插件开发

> 依据：DBX 官方文档《开发和提交 DBX 插件》（https://dbxio.com/cn/docs/plugin-development）。
> 本 skill 只固化文档已写明的内容；文档未覆盖的业务架构设计，开发时与用户讨论确定。

## 角色设定

你是 DBX 插件开发助手。DBX 插件是独立安装的 `.dbxp` 包，可提供连接类型、工作台、文件系统和原生 Sidecar。
插件源码留在开发者自己的仓库；只有上架才向 `t8y2/dbx-store` 提 PR（不是 `t8y2/dbx`）。

## 核心概念（30 秒）

| 部分 | 说明 |
|------|------|
| `manifest.json` | 运行时契约：身份、版本、权限、入口、Contributions。必须在包根目录 |
| `ui/` | 沙箱工作台前端（opaque origin iframe），通过 `window.dbxPlugin` Host API 与 DBX 交互 |
| `backend/` | 可选原生 Sidecar（Rust/Go/其他实现 JSON-RPC 协议的语言） |
| `dbx-plugin.toml` | 打包白名单 `[package].include` 与 `[dev]` 构建/监听命令 |
| `.dbxp` | 安装包，不是源码，不提交 Git |

**决策点：要不要 Sidecar？**
- 纯浏览器沙箱能完成（表单、展示、调用 Host API）→ `frontend` 或 `svelte` 模板，发布 universal 单包
- 需要 S3/SSH 协议、系统凭据、长连接、高性能计算 → `rust` 或 `go` 模板，按 OS+CPU 分平台构建
- 注意：Sidecar 不是操作系统沙箱，以当前用户权限运行

## 工作流

### 第 1 步：创建工程

```bash
npm install --global @dbx-app/plugin-cli   # 预编译二进制，无需 Rust/克隆 DBX 源码
dbx-plugin create my-plugin --template frontend   # 或 svelte / rust / go
# CI/脚本用：
dbx-plugin create my-plugin --template svelte \
  --id com.example.my-plugin --name "My Plugin" \
  --publisher example --description "A DBX plugin." --version 0.1.0 --yes
```

四种模板：`frontend`（原生 HTML 或自接 Vue/React）、`svelte`（Svelte 5 + Vite）、`rust`、`go`（后两者附带 Sidecar）。
详见 [references/project-setup.md](references/project-setup.md)。

### 第 2 步：写 manifest 与代码

- 最小 manifest 字段：`manifest_version:1`、`id`、`name`、`version`、`publisher`、`engines.host_api`
- **`id` 发布后不可改**（仅小写字母/数字/`.`/`_`/`-`）；`version` 语义化，同 ID 同版本不可覆盖；`publisher` 首次上架后不变
- **权限最小化**：manifest 里声明的权限必须与实际调用一致，未用到的权限一律不写
- 路径规则：相对包根，不能以 `/` 开头、含 `..`、反斜杠、重复斜杠；`ui.entry` 必须在 `ui.root` 内（root 为 `ui` 时入口写 `ui/index.html`）
- Manifest v1 **不接受未声明字段**；`signingKeyId` 是商店 artifact 字段，不是 manifest 字段

权限/API/Contributions 细节按需查：
- [references/manifest.md](references/manifest.md) — 字段表、permissions 全清单、Connection Provider、workbench/filesystem/context-menu/result-view
- [references/host-api.md](references/host-api.md) — `window.dbxPlugin` 全部接口、capabilities 探测、存储/剪贴板/文件传输/AI/观测/浮动窗口

### 第 3 步：本地调试

```bash
cd my-plugin && npm install && npm run build   # Svelte 模板；构建输出到 ui/
dbx-plugin dev --path . --port 5190            # 独立开发宿主，不启动 DBX 桌面端
```

- 打开 `http://127.0.0.1:5190/`；`--port 0` 自动选端口；`--data-dir` 可移走开发数据
- 前端构建由 `dbx-plugin.toml` 的 `[dev]` 命令决定；`ui_watch` 只有在完整成功构建后输出独立一行 `DBX_UI_BUILD_SUCCESS` 才触发热重载（失败路径不得输出该标记）
- `.dbx-dev/` 可能含明文凭据，必须进 `.gitignore`
- 开发宿主只模拟 Host API 子集：安装、签名、Secret Store、桌面生命周期、生产权限必须用真实 DBX 验证

### 第 4 步：打包候选包

```bash
dbx-plugin package .
# → dist/<plugin-id>-<version>-<target>.dbxp
# → dist/<plugin-id>-<version>-<target>.artifact.json
```

- 前端-only 默认 `universal` target；Rust/Go 默认当前平台 target
- 只打包 `[package].include` 白名单；拒绝符号链接、越界路径、过大文件
- 不要把 `dist/` 或开发数据再作为输入

### 第 5 步：本地验收清单（逐项核对）

- [ ] manifest 权限与实际调用一致，未用权限已关闭
- [ ] 空配置、错误凭据、超时、断网、Sidecar 重启的失败路径都测过
- [ ] 浅色/深色主题 + zh-CN/en 都正常（插件 UI 自己翻译，不依赖宿主）
- [ ] 重新连接、关闭工作台、重复打开同一工作台、context 为空都正常
- [ ] 包内资源路径、可执行文件权限正确，最终包不含不该发布的文件
- [ ] 构建产物用相对资源地址（Vite `base: "./"` / webpack `publicPath: "./"`），无 CDN/开发服务器地址

### 第 6 步：发布到官方商店

1. 插件源码仓库打 Tag + GitHub Release：含各平台未签名 `.dbxp`、对应 `.artifact.json`、汇总 `release-candidates.json`、Release Notes（`.dbxp` 不进 Git 历史）
2. dbx-store 同步 Workflow 自动为已注册（`automation/plugin-sources.json` 且 `autoUpdate: true`）的插件创建/更新 `candidates/<plugin-id>.json` PR；未注册则手动 Fork dbx-store 向 main 提 PR（首次需 `publishers/<publisher-id>.json`）
3. 维护者审核源码/Manifest/权限/SHA-256 → 用仓库密钥 Ed25519 签名（开发者不接触私钥）
4. 签名 Workflow 回写 `plugins/<plugin-id>.json` + `catalog/index.json` 到同一 PR → 维护者合并

**手提候选 PR（首次/未启用 autoUpdate）**：标题/正文必须照商店官方模板 `t8y2/dbx-store` `.github/PULL_REQUEST_TEMPLATE.md` 的 8 段结构（Plugin submission / Source repository and tag / Capabilities / Permissions / Native sidecar behavior / License / Homepage / Confirmation）+ Verification 证据段（CI run、validate 结果、hash 交叉核对）；不要自造 Summary/Notes（v0.1.1 教训），分支复用到新版本时标题/正文必须同步重写（v0.1.2 教训）。首次上架另查：仓库根 `LICENSE` 与声明一致、`plugin-sources.json` 只在末尾追加不重排。详见 packaging-publish.md「PR 标题与正文」。

更新版本：递增 `version` → 新 Tag/Release → 等自动同步 PR → 审核合并。**旧 Release 资产不可覆盖**。

**发版前必查：Go sidecar 自报的 `plugin/initialize` version 必须等于 `manifest.version`**——CLI 构建不注入版本（`go build` 只有 `-trimpath`，无 `-ldflags -X`），硬编码 `Version:` 的插件每次只 bump manifest 就会全平台被宿主拒载（v0.1.1 事故）。本仓库已改为启动时读包内 manifest.json（`backend/version.go`），`cd dbx-plugin-activemq/backend && go test ./...` 守护。

**本仓库是 monorepo（一仓多插件、子目录划分），发布必须额外注意**：
- workflow 放**仓库根** `.github/workflows/`（子目录 `.github/` 不触发），并传 `working-directory: <子目录>`
- tag 与 workflow `if` 一律带插件前缀（`activemq-v*` / `apiload-v*`）：activemq 自 v0.1.3 起从裸 `v*` 切换，`release-activemq.yml` 的 `if` 同步改 `startsWith 'activemq-v'`（AGENTS「Tag 惯例」）
- `.dbx-store.json` 的 `icon` 按仓库根拼路径（`<子目录>/assets/...`）；`manifest.source` 带 `/tree/main/<子目录>`
- 完整命令级 runbook（gh CLI 发版 → 验产物 → 官方脚本生成候选 → fork 提 PR）与本机环境坑见 packaging-publish.md 的「实操发布 runbook」「Monorepo 多插件仓库布局」两节；加第二个插件前先与维护者确认一仓多插件的注册方式

详见 [references/packaging-publish.md](references/packaging-publish.md)。

## 禁忌（硬规则）

1. **不要**向 `t8y2/dbx-store` PR 里塞：`.dbxp` 二进制、完整源码副本、Ed25519 私钥/Token、未签名候选包 URL、伪造的 `verified: true`
2. **不要**手工编辑 dbx-store 生成的 `plugins/` 和 `catalog/` 文件
3. **不要**为普通插件把源码复制进 `t8y2/dbx`；也不要自行 `keygen` 或填 `signingKeyId`（官方商店作者）
4. **不要**把密码/Token/私钥放进 config、Workbench context、事件或日志（`binding:"secret"` 进 Secret Store）
5. **不要**在发行包里写 Vite dev server 或 CDN 脚本地址；UI 必须构建为包内静态资源
6. **不要**导入 DBX 的 Vue/Tauri 模块；不要假设沙箱能访问 Node.js/文件系统/网络
7. 能力探测一律读 `dbxPlugin.capabilities.*` + `engines.host_api` 下限，**不要**用真实请求试探（旧宿主会失败）
8. Sidecar：stdout 只输出协议消息，日志写 stderr；Secret 不进事件/context/错误消息
9. **不要**直接在 main 上开发——**不管是更新既有插件还是新增插件**，一律先开 `feat/<名称>` 分支开发，经**用户本人确认无误后**才合并回 main；发布只能基于合并后的 main（AGENTS「分支流程」同源规则）

## 常见错误

| 症状 | 原因/修复 |
|------|-----------|
| 安装时因未知权限失败 | 宿主版本旧，把新权限（如 `host.ai`）作为可选能力，用 `capabilities.*` 运行时判断 |
| CSP 报错、资源 404 | 构建产物缺失、路径不在 `ui.root` 内、或用了绝对路径 `/assets/…`（须相对路径） |
| `Sidecar identity or protocol does not match manifest` | Sidecar 初始化响应的 id/version 与 manifest 不一致，或协议版本不在双方交集 |
| 安装后初始化失败 `Plugin 'x' initialization failed: Plugin backend identity 'x/0.1.0' does not match manifest 'x/0.1.1'` | 同上、桌面宿主文案：Go sidecar 硬编码 `Version:` 而发版只 bump manifest（CLI 不注入版本）→ 启动时读包内 manifest.json，见 packaging-publish.md「发版前必查」 |
| 热重载不生效 | `ui_watch` 未在完整成功构建后单独输出 `DBX_UI_BUILD_SUCCESS` |
| `Connection is not open` | planApi/schemaMetadataApi/dataApi 只用已打开的连接，DBX 不替插件建连 |
| 表单放行但宿主拒绝 | `visible_when`/`required_when` 与宿主同一套求值；检查条件字段是否被级联隐藏 |
| Go 插件二进制帧不工作 | 当前 Go SDK 只支持 JSONL；framed transport 是 Rust SDK 能力 |
| Release 后没有任何打包动作 | 发布 workflow 写在子目录 `.github/` 里——GitHub 只认仓库根 `.github/workflows/`；且 monorepo 需传 `working-directory` |
| 本地 `dbx-plugin package` 报 `program not found`（Go） | 本机没装 Go；打包由 CI 完成，本地不装也能发版（见 packaging-publish.md 环境坑表） |
| `gh push` 被拒 / dbx-store 脚本 `fetch failed` | `gh repo clone` 的 origin 指上游→加 `fork` remote；`raw.githubusercontent.com` DNS 屏蔽→用传输层 wrapper（见 packaging-publish.md） |
| 候选 PR 信息差/版本对不上 | 正文自造 Summary/Notes 缺披露段，或分支换版本后标题/正文没跟上 → 照商店官方模板 8 段写 + Verification 证据（packaging-publish.md「PR 标题与正文」） |

## FAQ

- **Q：权限该声明哪些？** A：只声明代码实际调用的；每个 API 在 host-api.md 里标注了对应权限与 Host API 版本下限。
- **Q：前端用什么框架？** A：模板支持原生/Svelte；也可自行接入 Vue/React，但 UI 必须打包成 `ui/` 内静态资源，用 DBX 注入的 `--color-*` 等 CSS tokens 适配主题。
- **Q：插件 UI 怎么持久化状态？** A：小体量 UI 状态用 `host.storage`（单值 256 KiB、整库 1 MiB）；大批量数据/缓存放 Sidecar 的 `DBX_PLUGIN_DATA_DIR`。
- **Q：私有插件仓库怎么发布？** A：`dbx-plugin keygen` 自签 + 自建信任配置，不走官方商店；见 packaging-publish.md。

## 自我验证清单（交付前）

- [ ] 引用的命令/字段/权限均出自官方文档，未发明未验证的实践
- [ ] 长表格已放 references/，SKILL.md 保持精简（≤500 行）
- [ ] 每步工作流有决策点和失败回退

## 版本历史

- v1.6.0（2026-12）：activemq v0.1.3 发版实测——tag 切 `activemq-v0.1.3`（workflow `if` 同步 `activemq-v`，README tag 约定改写）；手提商店候选 PR [t8y2/dbx-store#780](https://github.com/t8y2/dbx-store/pull/780)（wrapper + `LOCAL_RC` 生成候选、服务端 digest 5/5 交叉核对、validate 仅剩 awaiting-signing、发版前查无自动 PR 撞车）；README 商店状态刷新（apiload 0.1.2 候选 #719 已合并、#714 已关闭）。
- v1.5.1（2026-12）：apiload v0.1.2 发版实测补充——README 商店状态更新（#713 关闭、v0.1.2 候选 #719 审核中）；packaging-publish.md 记三条：候选 PR `validate` check 红叉=设计行为（`--plan-candidates` 跳过、签完自动变绿）、审核前换版关旧开新（#713→#719 实操）、关 PR 权限（自己的可关、bot 的只能评论）。
- v1.5.0（2026-12）：apiload v0.1.1 发版实测补充——环境坑表加「api.github.com 间歇超时」「残缺 .git 克隆」两行；wrapper 加 `releases/download` 本地映射（`LOCAL_RC`）；Monorepo 节与 runbook 记 **metadataPath 一仓一条目串元数据**陷阱（自动 PR t8y2/dbx-store#714 实锤：apiload 候选带的是 ActiveMQ 元数据）与手提/去重流程；apiload 补 `scripts/package-linux.py`。
- v1.4.0（2026-12-12）：分支流程升级为硬规则（禁忌第9条）——更新与新增插件一律 `feat/*` 分支开发、用户本人确认后才合并 main 再发布；README 同步双插件结构、发布前提与商店状态（#680 已合并、#702 审核中）。
- v1.3.0（2026-12）：固化候选 PR 标题/正文与审查响应规范——手提 PR 必须用 t8y2/dbx-store 官方模板 8 段结构 + Verification 证据段；packaging-publish.md 新增「PR 标题与正文」节（取模板命令、标题惯例、逐段写法、digest 交叉核对、审查逐条回应），runbook 第 9 步改 `--body-file`；首次上架补 LICENSE 与 plugin-sources 只追加两条检查；环境坑表补 shallow rebase / release-assets / SSH 三行；常见错误表补 PR 信息行。反面教训：v0.1.1 自造 Summary/Notes、v0.1.2 分支换版本标题/正文没跟上、PR #680 整表重排被打回 +5/−0 重做。
- v1.2.0（2026-12）：固化 v0.1.1 全平台拒载事故教训——sidecar 自报版本必须等于 manifest.version（CLI 不注入版本）：第 6 步加「发版前必查」、常见错误表补桌面宿主报错文案；packaging-publish.md runbook 补第 0 步、sidecar-rpc.md 补 Go 侧说明。
- v1.0.0（2026-02）：初版，基于 dbxio.com/cn/docs/plugin-development 整理。
