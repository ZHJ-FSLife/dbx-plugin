# DBX Plugin Monorepo

DBX 插件的多插件仓库（monorepo）：**一个仓库管理多个插件，按子目录划分**。当前包含 ActiveMQ Console 插件。

- 插件文档：[dbx-plugin-activemq/README.md](dbx-plugin-activemq/README.md)（功能矩阵、协议验证、开发细节）
- 开发/发布知识库：[.pi/skills/dbx-plugin-dev/](.pi/skills/dbx-plugin-dev/SKILL.md)（本仓库 AI agent 的权威指引，含完整发布 runbook 与环境坑）
- 官方文档：https://dbxio.com/cn/docs/plugin-development

## 仓库结构

```
dbx-plugin/
├── .github/workflows/
│   └── release-activemq.yml      # 发布 workflow（⚠️ 必须在仓库根，子目录的 .github 不触发）
├── dbx-plugin-activemq/          # 插件子目录（每个插件一个）
│   ├── manifest.json             # 运行时契约：身份/版本/权限/入口
│   ├── dbx-plugin.toml           # 打包白名单 + 后端二进制名
│   ├── .dbx-store.json           # 商店元数据（icon/releaseNotes/localizations）
│   ├── backend/                  # Go sidecar：Jolokia 客户端 + activemq/* RPC
│   ├── ui/index.html             # 工作台 UI（vanilla，DBX 主题 tokens，zh-CN/en）
│   ├── scripts/package-linux.py  # linux 跨平台打包（CLI 拒绝 cross-target）
│   └── README.md                 # 插件功能与验证文档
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
cd dbx-plugin-activemq
dbx-plugin dev --path . --port 5190    # 独立开发宿主，无需 DBX 桌面端
```

### 打包

```bash
cd dbx-plugin-activemq
dbx-plugin package .                   # windows-x64（本机打包）
# linux-x64：CLI 拒绝 cross-target，走交叉编译 + 脚本（详见插件 README「Linux package」节）
```

产物在 `dist/`（已 gitignore，**不提交**）。

## 发布流程

1. 递增 `manifest.json` 的 `version` → commit + push
2. `gh release create vX.Y.Z ...` 创建 Release → CI 自动构建 5 平台候选并上传 `release-candidates.json`
3. 商店候选 PR：首次需手提（`candidates/` + `publishers/` + `automation/plugin-sources.json` 注册）；**autoUpdate 注册后新版本由同步 workflow 每小时自动开 PR**
4. 维护者审核 → Ed25519 签名 → 合并上架

**硬规则**：旧 Release 资产不可覆盖；同 ID 同版本不可替换；`.dbxp` 不进 Git。

完整命令级 runbook 见 [packaging-publish.md](.pi/skills/dbx-plugin-dev/references/packaging-publish.md)。

### 商店状态

- 插件 `com.zhjfs.activemq`（publisher: zhjfs）：候选 PR [t8y2/dbx-store#680](https://github.com/t8y2/dbx-store/pull/680)（审核中），`autoUpdate` 已随 PR 注册

## 新增插件

1. 在 `dbx-plugin-<name>/` 子目录创建插件（`dbx-plugin create`）
2. 复制根 workflow `release-activemq.yml`，改 `working-directory`、文件名、`if` 的 tag 前缀条件
3. 修正路径：`.dbx-store.json` 的 `icon` 按**仓库根**拼（`<子目录>/assets/...`），`manifest.source` 带 `/tree/main/<子目录>`
4. Tag 加插件前缀区分（如 `activemq-v0.2.0`——tag 是仓库级资源，单插件期间的 `v*` 惯例见 skill）

规则细节与已知限制（多插件同步）见 [SKILL.md「Monorepo 多插件仓库布局」](.pi/skills/dbx-plugin-dev/references/packaging-publish.md)。
