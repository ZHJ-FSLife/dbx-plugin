# DBX Plugin Monorepo

DBX 插件的多插件仓库（monorepo）：**一个仓库管理多个插件，按子目录划分**。当前包含 **ActiveMQ Console**（`dbx-plugin-activemq/`）与 **API Load Test**（`dbx-plugin-apiload/`）两个插件。

- 插件文档：[dbx-plugin-activemq/README.md](dbx-plugin-activemq/README.md)（功能矩阵、协议验证）、[dbx-plugin-apiload/README.md](dbx-plugin-apiload/README.md)（压测引擎、UI、发布约定）
- 开发/发布知识库：[.pi/skills/dbx-plugin-dev/](.pi/skills/dbx-plugin-dev/SKILL.md)（本仓库 AI agent 的权威指引，含完整发布 runbook 与环境坑）
- 官方文档：https://dbxio.com/cn/docs/plugin-development

## 仓库结构

```
dbx-plugin/
├── .github/workflows/
│   ├── release-activemq.yml      # 发布 workflow（⚠️ 必须在仓库根，子目录的 .github 不触发；tag 前缀 activemq-v*）
│   └── release-apiload.yml       # 同上，tag 前缀 apiload-v*
├── dbx-plugin-activemq/          # 插件子目录（每个插件一个）
│   ├── manifest.json             # 运行时契约：身份/版本/权限/入口
│   ├── dbx-plugin.toml           # 打包白名单 + 后端二进制名
│   ├── .dbx-store.json           # 商店元数据（icon/releaseNotes/localizations）
│   ├── backend/                  # Go sidecar：Jolokia 客户端 + activemq/* RPC
│   ├── ui/index.html             # 工作台 UI（vanilla，DBX 主题 tokens，zh-CN/en）
│   ├── scripts/package-linux.py  # linux 跨平台打包（CLI 拒绝 cross-target）
│   └── README.md                 # 插件功能与验证文档
├── dbx-plugin-apiload/           # API 压测插件（com.zhjfs.apiload）
│   ├── backend/                  # Go sidecar：VU 引擎/4 曲线/直方图/1Hz 事件
│   ├── ui/index.html             # curl 解析/实时曲线/结果与历史弹窗/双语帮助
│   ├── scripts/package-linux.py  # linux 跨平台打包（CLI 拒绝 cross-target，同 activemq）
│   ├── .pi/skills/api-load-test/ # 插件 skill：需求基线、引擎契约、审查护栏
│   ├── PR-DISCLOSURE.md          # 商店 PR 8 段披露预写（发版后填空即用）
│   └── README.md                 # 使用/开发/发布说明
└── .pi/skills/dbx-plugin-dev/    # 开发与发布 skill（workflow 规则、runbook、环境坑）
```

## 快速上手

### 环境要求

| 工具 | 用途 | 备注 |
|------|------|------|
| Node.js | plugin-cli | `npm install -g @dbx-app/plugin-cli`（版本与 workflow 的 `plugin-cli-version` 一致） |
| Go 1.22+ | Go sidecar 构建 | 打包时 CLI 自带 SDK + GOWORK，无需手动配 |
| GitHub CLI (`gh`) | 发版、商店 PR | `gh auth login` |
| Python 3.12 | linux 打包脚本 | 仅 `package-linux.py` 需要 |

### 本地调试

```bash
cd dbx-plugin-<name>                # activemq 或 apiload
dbx-plugin dev --path . --port 5190    # 独立开发宿主，无需 DBX 桌面端
GOARCH=amd64 go test ./...             # Go 后端测试（本机386 Go，见 skill 环境坑）
```

### 打包

```bash
cd dbx-plugin-<name>
dbx-plugin package .                   # windows-x64（本机打包）
# linux-x64：CLI 拒绝 cross-target，走交叉编译 + 脚本（详见插件 README「Linux package」节）
```

产物在 `dist/`（已 gitignore，**不提交**）。

## 发布流程

**前提（硬规矩）**：不管是更新既有插件还是新增插件，**一律先开 `feat/<名称>` 分支开发，经你本人确认无误后才合并回 main，发布只能基于合并后的 main**（见 SKILL「禁忌」与 AGENTS「分支流程」）。

1. （在已确认合并的 main 上）递增 `manifest.json` 的 `version` → commit + push
2. `gh release create <插件前缀>vX.Y.Z ...` 创建 Release → CI 自动构建 5 平台候选并上传 `release-candidates.json`
   （tag 前缀：一律 `<name>-v*`——activemq 自 v0.1.3 起从裸 `v*` 切换，`release-activemq.yml` 的 `if` 同步改为 `startsWith 'activemq-v'`；apiload 用 `apiload-v*`，各 workflow 的 `if` 条件对应前缀）
3. 商店候选 PR：**一律手提**（`candidates/<plugin-id>.json`；首次上架另加 `publishers/` + `automation/plugin-sources.json` 注册）。本仓 `autoUpdate` 已在 [dbx-store#729](https://github.com/t8y2/dbx-store/pull/729) 被禁用（单条目 `metadataPath` 指 activemq，覆盖不了两插件——自动同步曾给 apiload 带上 ActiveMQ 元数据，#714 实锤），因此**没有自动候选 PR，也不存在撞车问题**；发版后仍建议 `gh pr list --repo t8y2/dbx-store --search "<plugin-id> in:title" --state open` 确认无意外 PR。若将来维护者改为一仓多条目 + autoUpdate，再切回自动流程
4. 维护者审核 → Ed25519 签名 → 合并上架

**硬规则**：旧 Release 资产不可覆盖；同 ID 同版本不可替换；`.dbxp` 不进 Git。

完整命令级 runbook 见 [packaging-publish.md](.pi/skills/dbx-plugin-dev/references/packaging-publish.md)。

### 商店状态

- 插件 `com.zhjfs.activemq`（publisher: zhjfs）：在架 **0.1.3**（候选 PR [#780](https://github.com/t8y2/dbx-store/pull/780) 已合并）；0.1.4 候选 [#789](https://github.com/t8y2/dbx-store/pull/789) 已关闭（跳版，被 0.1.5 取代）；**0.1.5 候选 PR [#791](https://github.com/t8y2/dbx-store/pull/791) 审核中**（手提，发版前查过无撞车；BytesMessage 浏览展示版）
- 插件 `com.zhjfs.apiload`（publisher: zhjfs）：在架 **v0.1.2**（候选 PR [#719](https://github.com/t8y2/dbx-store/pull/719) 已合并；v0.1.1 的 #713 发版前发现 bug 已关闭、由 0.1.2 取代；串元数据的自动 PR #714 已关闭）

## 新增插件

0. **先开 `feat/<名称>` 分支**，开发全程在分支上，用户本人确认后才合并回 main（硬规矩，见发布流程「前提」）
1. 在 `dbx-plugin-<name>/` 子目录创建插件（`dbx-plugin create`）
2. 复制根 workflow `release-activemq.yml`，改 `working-directory`、文件名、`if` 的 tag 前缀条件
3. 修正路径：`.dbx-store.json` 的 `icon` 按**仓库根**拼（`<子目录>/assets/...`），`manifest.source` 带 `/tree/main/<子目录>`
4. Tag 加插件前缀区分（如 `activemq-v0.2.0`——tag 是仓库级资源，单插件期间的 `v*` 惯例见 skill）

规则细节与已知限制（多插件同步）见 [SKILL.md「Monorepo 多插件仓库布局」](.pi/skills/dbx-plugin-dev/references/packaging-publish.md)。
