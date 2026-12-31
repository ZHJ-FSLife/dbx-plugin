# 打包、调试与发布到 DBX 商店

> 来源：官方文档「构建候选包」「本地调试和验证」「提交官方商店的完整流程」「更新已有插件」「签名和发布者身份」「应该提交到哪个仓库」。

## 仓库归属（先想清楚改哪里）

| 你要修改的内容 | 提交位置 | 向 DBX 官方提 PR？ |
|----------------|----------|--------------------|
| 插件前端、Rust/Go 后端、测试和发布脚本 | 插件自己的源码仓库 | 否；在自己仓库开发和发布 |
| 新插件上架、版本更新、商店图标和介绍 | `t8y2/dbx-store` | 是，目标分支 main |
| DBX 插件 Host、Manifest/Marketplace Schema、SDK、CLI、Packager | `t8y2/dbx` | 是，目标分支 main |
| DBX 官方示例或插件开发文档 | `t8y2/dbx` | 是 |
| 某个第三方插件自身的 Bug | 该插件的源码仓库 | 不要提交到 dbx-store |
| 自定义或企业私有仓库 | 你的私有仓库 | 不需要向官方商店提交 |
| 数据库厂商 JDBC Driver JAR | 不提交到 Git | 用户在本机/服务器导入 |

> **插件上架 PR 提交到 `t8y2/dbx-store`，不是 `t8y2/dbx`。**
> DBX 官方维护但需独立发布节奏的插件也用独立源码仓库；只有与 Host 强耦合的最小示例、SDK 验证项目或维护者明确同意的组件才放进 t8y2/dbx。

## Monorepo 多插件仓库布局（本仓库实测 2026-12）

官方文档按「一个插件 = 一个仓库」编写；本仓库是**一个仓库管理多个插件、按子目录划分**（当前：`dbx-plugin-activemq/`、`dbx-plugin-apiload/`）。已验证的布局规则：

| 项 | 规则 | 违反后果 |
|----|------|----------|
| 发布 workflow | 必须在**仓库根** `.github/workflows/`（如 `release-activemq.yml`），子目录里的 `.github/` **完全不触发** | Release 后无任何打包动作 |
| `working-directory` | 传给官方 reusable workflow（`plugin-release-reusable.yml` 有此输入，默认 `.`），指向插件子目录 | 打包命令在仓库根找不到 manifest，直接失败 |
| `.dbx-store.json` 的 `icon` | 按**仓库根**拼 raw URL：`<子目录>/assets/plugin.svg`，不是包内相对路径 | 商店图标 404 |
| `manifest.source` | 指向子目录：`https://github.com/<owner>/<repo>/tree/main/<子目录>` | 商店链接落到仓库根 |
| `automation/plugin-sources.json` 注册 | `metadataPath` 支持子目录路径（`discover-plugin-releases.mjs` 校验 `^\.?[A-Za-z0-9._/-]+$`，禁 `..`） | 同步读不到商店元数据 |
| Tag | 单插件期间用 `v0.1.0`（与已注册插件惯例一致）；**第二个插件起必须加前缀区分**（如 `activemq-v0.1.0`），因 tag 是仓库级资源（2026-12 实测：activemq 自 v0.1.3 起也已从裸 `v*` 切到 `activemq-v*`） | 第二个插件 tag 冲突 |
| 触发条件 | workflow job 加 `if: startsWith(github.event.release.tag_name, '<name>-v')`，避免未来其它 tag 误触发（模板旧写法是 `'v'`；apiload 用 `'apiload-v'`，activemq 自 0.1.3 起用 `'activemq-v'`——**改 tag 前缀必须同步改 `if`**，否则 Release 后无任何打包动作） | 无关 tag 触发打包 / 新前缀 tag 不触发 |

> **多插件同步的已知限制**：`plugin-sources.json` 按**仓库**注册且 `discover-plugin-releases.mjs` 每仓只取**最新一个**含 `release-candidates.json` 的 Release。两插件交替发版时理论上可能漏同步（sync 是每小时幂等全量跑，通常能兜住）。加第二个插件前，先向 dbx-store 维护者确认 monorepo 多插件的注册方式（是否一仓多条目）。
>
> **2026-12 实锤（一仓一条目 + metadataPath 指 activemq）**：同步 workflow 给 apiload 生成的候选带的是 **ActiveMQ Console** 的 name/icon/localizations/releaseNotes——自动 PR t8y2/dbx-store#714 与手提的 #713 逐 key diff 坐实。根因是 `plugin-sources.json` 按仓库注册、单条目 `metadataPath` 只能指一个插件；**后续维护者已在 #729 把本仓 `autoUpdate` 整个禁用，两插件一律手提、不再有撞车问题**（查意外 PR 的命令仍值得跑：`gh pr list --repo t8y2/dbx-store --search "<plugin-id> in:title" --state open`）。历史教训：撞车时 fork 无权关上游 PR，只能评论警示请维护者关（案例：#714 评论后待关）。

根 workflow 模板（已验证可跑通 5 平台矩阵）：

```yaml
name: Release DBX plugin (<插件名>)
on:
  release:
    types: [published]
permissions:
  contents: write
jobs:
  release:
    if: ${{ startsWith(github.event.release.tag_name, 'v') }}
    uses: t8y2/dbx/.github/workflows/plugin-release-reusable.yml@plugin-cli-v0.1.11
    with:
      release-tag: ${{ github.event.release.tag_name }}
      working-directory: <插件子目录>
      package-command: dbx-plugin package .
      package-path: dist/*.dbxp
      metadata-path: dist/*.artifact.json
      plugin-cli-version: 0.1.11
      go-version: "1.22.x"   # 纯前端插件留空；有 Go Sidecar 才填
      rust-toolchain: ""      # 有 Rust Sidecar 才填 stable
```

## 打包候选包

```bash
dbx-plugin package .
# → dist/<plugin-id>-<version>-<target>.dbxp          （未签名审核候选包）
# → dist/<plugin-id>-<version>-<target>.artifact.json （target/url/sha256/size 元数据）

dbx-plugin package . --target universal --output-dir dist \
  --artifact-url https://downloads.example.com/my-plugin.dbxp
```

- 前端-only 默认 `universal` target；Rust/Go 默认当前平台 target（含 Sidecar 需按 OS+CPU 分别构建）
- 只打包 `dbx-plugin.toml` 的 `[package].include` 白名单；拒绝符号链接、越界路径、`.dbx-dev`、过大的文件、不安全输出位置
- 不要把 `dist/` 或开发数据再次作为输入目录
- 官方插件作者**不创建或持有 DBX Store 私钥**；生成的 GitHub Release 工作流按平台构建候选包并合并出 `release-candidates.json`

## 本地调试

```bash
dbx-plugin dev --path . --port 5190          # 独立开发宿主，不启动 DBX 桌面端
dbx-plugin dev --path . --data-dir /tmp/my-plugin-dev
# --port 0 或端口被占用时自动选可用端口
```

- 打开终端输出的 `http://127.0.0.1:5190/`
- dev 不自动安装前端依赖；构建由 `dbx-plugin.toml` 的 `[dev]` 命令决定
- `ui_watch` 需在完整成功构建后单独输出一行 `DBX_UI_BUILD_SUCCESS` 才热重载
- 调试页：语言/主题/自动重载/日志面板；日志内存保留最近 500 条，密码、Token、Manifest Secret 脱敏
- `.dbx-dev/` 可能含明文凭据——**必须 .gitignore**
- 脱敏日志脚本读取：`curl -sS 'http://127.0.0.1:5190/api/diagnostics?after=0&limit=100&level=error'`（后续用 `nextAfter`、`instanceId`）
- 开发宿主只模拟受支持的 Host API 子集；**安装、签名、真实 Secret Store、桌面端生命周期、生产权限必须再用真实 DBX 验证**

### 本地测试未签名包

插件中心显式开启「**允许安装未签名开发包**」；该选项不会放宽官方商店安装校验。

## 提交官方商店的完整流程

### 第一步：发布源码和候选 Release

插件源码仓库创建版本 Tag 和 GitHub Release，包含：
- 每个平台的未签名 `.dbxp` 候选包
- 每个候选包对应的 `.artifact.json`
- 汇总后的 `release-candidates.json`
- Release Notes 和对应源码 Tag

候选包可放 GitHub Releases/CDN/对象存储，但**不要把 .dbxp 提交到 Git 历史**。

### 第二步：让 dbx-store 自动创建候选 PR

> **本仓现状（2026-12，dbx-store#729）**：`plugin-sources.json` 单条目 `metadataPath` 只能指一个插件，曾给 apiload 候选串上 ActiveMQ 元数据（#714），维护者已把本仓 `autoUpdate` 整个禁用——**本仓两个插件发版一律走「首次上架」式手提候选 PR**，不存在自动 PR 撞车。以下自动机制描述仅适用于 `autoUpdate: true` 的仓库。

- dbx-store 同步 Workflow 定期检查 `automation/plugin-sources.json` 中已注册且 `autoUpdate: true` 的公开插件仓库
- 读取最新 Release 的 `release-candidates.json`，创建或更新唯一的 `candidates/<plugin-id>.json`
- 已启用自动更新的作者**不需要**每版本手工建 Issue/PR，也不需要在插件仓库配置签名 Secret
- 首次上架或要改商店展示字段时，才按 dbx-store 贡献指南提供发布者和候选信息

**`.dbx-store.json`**（可选商店元数据，仅首次登记或主动改名称/标签/许可证/主页时用；非运行时 Manifest，不放签名私钥）：

```json
{
  "name": "Example Files",
  "description": "Browse files from an example service.",
  "icon": "assets/plugin.svg",
  "tags": ["files", "storage"],
  "permissions": ["host.workbench"],
  "source": "https://github.com/example/dbx-plugin-files",
  "homepage": "https://github.com/example/dbx-plugin-files",
  "license": "Apache-2.0",
  "releaseNotes": "Initial release."
}
```

允许字段：name、description、icon、tags、permissions、source、homepage、license、releaseNotes、localizations。
`autoUpdate` 是 dbx-store 侧注册字段，不是此文件字段。

**首次上架（未登记自动同步时）**：手动 Fork dbx-store，向 main 提一个 PR，包含：
- `publishers/<publisher-id>.json`（发布者首次需要）
- `candidates/<plugin-id>.json`
- `automation/plugin-sources.json` 注册源时**只在数组末尾追加自己的条目**，既有条目字节与顺序零改动——整表重排（如字母序）会与其它候选 PR 频繁冲突（PR #680 审查项：+73/−68 → 重做为 +5/−0）

同时检查**插件仓库根有 `LICENSE` 文件**且与 `.dbx-store.json` 的 `license` 声明一致（缺了会被审查打回；只加 LICENSE 不动包字节，无需重新发版）。

不需要先创建单独 Issue；CI 会在签名前有意保持 `open candidate(s) awaiting DBX Store signing`，签名 Workflow 回写正式目录后才变绿。
也可提 PR 登记自动同步源（或请维护者登记）；无需在插件仓库加 App 私钥。

**候选文件关键结构**（只引用插件仓库自己的未签名 Release 资产，**不能填官方 signingKeyId**）：

```json
{
  "schemaVersion": 1,
  "id": "com.example.files",
  "publisher": "example",
  "version": "0.1.0",
  "name": "Example Files",
  "source": "https://github.com/example/dbx-plugin-files/tree/v0.1.0",
  "license": "Apache-2.0",
  "targets": [
    {
      "target": "universal",
      "url": "https://github.com/example/dbx-plugin-files/releases/download/v0.1.0/com.example.files-0.1.0-universal.dbxp",
      "sha256": "<64 位十六进制 SHA-256>",
      "size": 123456
    }
  ]
}
```

新版本仅提交新增版本；**生成的 `plugins/<plugin-id>.json` 和 `catalog/index.json` 不要手工编辑**。

### 第三步：DBX Store 审核并签名

维护者检查源码、Manifest、权限、候选 SHA-256、大小和原生行为。通过后受保护的签名 Workflow：
1. 按已审核 SHA-256 和大小下载候选包
2. 确认候选包没有已有签名，核对插件 ID 和版本
3. 使用 DBX Store 仓库密钥添加 **Ed25519 签名**
4. 发布最终 `.dbxp`、最终 artifact metadata 和 signing receipt

开发者不会接触官方仓库私钥。

### 第四步：合并候选 PR

签名 Workflow 把最终 `plugins/<plugin-id>.json` 和生成的 `catalog/index.json` 回写到同一候选 PR，签名包/artifact metadata/signing receipt 发布到 dbx-store Release；校验通过后维护者审核合并。

**上架/更新 PR 中不要包含**：
- `.dbxp` 二进制
- 插件完整源码副本
- Ed25519 私钥、Token 或下载凭据
- 未经 DBX Store 签名的候选包 URL
- 自行伪造的 `verified: true`

## 更新已有插件

1. 修改插件源码，**递增 `manifest.json` 的 `version`**（不复用旧版本号）
2. 发布新的源码 Tag 和候选 Release（**旧 Release 资产不可覆盖**）
3. 等同步 Workflow 创建/更新 `automation/plugin-release/<plugin-id>/<version>` 候选 PR
4. 维护者审核、签名并合并；目录随后包含新版本和对应平台包

> **审核前就换版怎么办（2026-12 #713→#719 实操）**：旧候选 PR 还没批、源码又递增了版本 → 直接**关掉旧 PR**（附 "superseded by <新 PR>" 说明）+ 按新版本重开一个 PR，比复用旧分支改标题/正文更稳（反面教训 2 的根因就是复用时漏改）。

未启用自动同步才手动按 dbx-store 贡献指南提交 `candidates/<plugin-id>.json`；新版本只提交新版本候选信息，不手工重写 `plugins/` 或 `catalog/`。

插件代码问题在插件源码仓库修复；只有目录、审核状态、最终下载地址、哈希、大小或商店文案变更才进 dbx-store。

## 签名和发布者身份

DBX 当前使用**单一仓库签名**：

| 概念 | 含义 |
|------|------|
| `publisher` | 作者归属和商店记录 |
| `signingKeyId` | 发布最终安装包的仓库密钥 |
| 官方插件 | DBX Store 审核后统一签名 |
| 自定义/私有仓库 | 仓库运营方维护自己的密钥 |
| 开发者签名/双签名 | 不是当前上架要求 |

- 人工审核决定插件能否展示；Ed25519 仓库签名保证审核后的安装包没被替换。签名**不能替代源码审查**，也不是原生 Sidecar 的操作系统沙箱
- **官方商店插件作者不要运行 keygen，也不要自行填写 signingKeyId**
- 私有仓库才用 CLI 高级签名工具：

```bash
dbx-plugin keygen company.plugins.release
source .dbx-repository-signing-key.env   # 32 字节 Ed25519 seed，Unix 权限 0600
# 输出 Key ID 和 Base64 公钥；私钥文件绝不能提交 Git
# 自定义仓库还必须把公钥加入自己的 DBX 信任配置
```

- `artifact.json` 的 target/url/sha256/size 绑定确切字节；官方签名后才增加 `signingKeyId`
- **已发布资产不可覆盖**：任何字节变化都必须递增插件版本并重新审核

## 实操发布 runbook（2026-12 从零验证，可直接复制）

> **前提（硬规矩）**：改动在 `feat/<名称>` 分支完成、经**用户本人确认无误并已合并回 main**——发布只能基于 main（AGENTS「分支流程」、SKILL「禁忌」第 9 条）。

### 前置（换电脑只需做一次）

```powershell
winget install --id GitHub.cli        # gh CLI
git config --global user.name/email    # 若新机器未配
git remote -v                          # 插件仓库需有可 push 的 remote（SSH）
gh auth login                          # 浏览器 OAuth，选 HTTPS 即可
npm install -g @dbx-app/plugin-cli@0.1.11   # 版本与 workflow 的 plugin-cli-version 一致
```

### 每次发版（bump version 后）

```bash
# 0. 发版前必查：sidecar 自报版本 == manifest.version
#    CLI 的 Go 构建只有 `go build -trimpath -o`，不注入版本（无 -ldflags -X）；
#    硬编码 Version 的插件每次 bump manifest 都会全平台被拒载（v0.1.1 事故，
#    宿主报错 "Plugin backend identity ... does not match manifest ..."）。
#    本插件 backend/version.go 启动时读包内 manifest.json，单测守护：
#    ⚠️ bump manifest.version 时必须同步改 version.go 的 fallbackVersion
#    常量（0.1.5 实测：只 bump manifest 会让 TestFallbackMatchesRepoManifest
#    直接红，方向正确——但要在 push 前跑一次，别等发版才撞上）：
    cd dbx-plugin-activemq/backend && go test ./...
# 0b. 跳版发新候选时，先关掉被取代的旧候选 PR（0.1.5 实测：0.1.4 的 #789
#     审核中但作者决定跳版 → close + 说明 superseded by <新 tag>，否则商店里
#     挂着两个 open 候选，维护者不知提哪个）：
    gh pr close <旧候选PR> --repo t8y2/dbx-store --comment "Superseded by <tag>."

# 1. 确认改动已提交并推送（Release 从默认分支的 workflow 构建）
git push origin main

# 2. 打 Release 触发 CI（旧资产不可覆盖，版本号必须递增；多插件前缀 tag：activemq-v0.1.3 / apiload-v0.1.1）
gh release create <插件前缀>vX.Y.Z \
  --repo <owner>/<repo> \
  --title "<插件名> vX.Y.Z" \
  --notes "<发布说明>"

# 3. 等构建（5 平台矩阵约 3-5 分钟）并验证
gh run list --repo <owner>/<repo> --limit 3
gh run watch <run-id> --repo <owner>/<repo> --exit-status
gh release view vX.Y.Z --repo <owner>/<repo> --json assets \
  --jq '.assets[] | "\(.name)  \(.size)B"'
# 期望：N 个平台 .dbxp + release-candidates.json

# 4. 核对候选摘要（身份/sha256/size）
gh release download vX.Y.Z --repo <owner>/<repo> \
  --pattern release-candidates.json --dir <tmp> --clobber
node -e "const c=require('<tmp>/release-candidates.json');\
  console.log(c.plugin.id, c.plugin.version, c.artifacts.length + ' targets')"

# 4b. 查有没有意外的自动 PR（本仓 autoUpdate 已在 #729 禁用，通常为空；见「Monorepo 多插件仓库布局」）
gh pr list --repo t8y2/dbx-store --search "<plugin-id> in:title" --state open
# 有自动 PR → 评论警示（fork 无权关上游 PR）请维护者关，用手提 PR 顶上；没有 → 可等自动或直接手提
```

### 首次上架：生成候选并提 PR

```bash
# 5. fork + 克隆 dbx-store（克隆的是上游，origin 指上游！）
gh repo fork t8y2/dbx-store --clone=false
gh repo clone t8y2/dbx-store <tmp>/dbx-store -- --depth 1
cd <tmp>/dbx-store

git remote add fork git@github.com:<你的 fork>.git   # push 到 fork 而非上游

# 6. 用官方脚本生成候选（本机 raw.githubusercontent.com DNS 被屏蔽时，
#    用下面的传输层 wrapper；否则直接 node scripts/sync-release-candidate.mjs）
node scripts/sync-release-candidate.mjs \
  --repository <owner>/<repo> \
  --tag vX.Y.Z \
  --release-candidates-url "https://github.com/<owner>/<repo>/releases/download/vX.Y.Z/release-candidates.json" \
  --metadata-url "https://raw.githubusercontent.com/<owner>/<repo>/vX.Y.Z/<子目录>/.dbx-store.json" \
  --output candidates/<plugin-id>.json

# 7. 首次上架还需 publishers/<publisher-id>.json
#    { "id": "<publisher>", "name": "<publisher>", "status": "unverified" }
#    并在 automation/plugin-sources.json 注册（metadataPath 指子目录 + autoUpdate:true）

# 8. 本地校验（预期唯一报错 = 官方设计的 "awaiting DBX Store signing"）
node scripts/validate.mjs

> 同一报错会让候选 PR 上的 `validate` check 显示**红叉——这是设计行为，不是 PR 有问题**：
> `validate.mjs` 对任何存在的 candidates 无条件 throw（错误原文末句 "passes once no candidates/*.json remain"），
> 签名 workflow `sign-plugin-pr.yml` 走 `validate.mjs --plan-candidates` 跳过该错；签名合并、候选文件移除后 check 自动变绿。
> （2026-12 #713 实查：本地同内容仅此一错 + 无关插件的本地化 warning。）

# 9. 还原 validate 的副产物（官方同步脚本同样这么处理），只提 3 个文件
git checkout -- catalog/index.json

git checkout -b add-<plugin-id>-candidate
git add candidates/<plugin-id>.json publishers/<id>.json automation/plugin-sources.json
git commit -m "chore(store): add <plugin-id>@<version> candidate"
git push -u fork <branch>

# PR 标题/正文必须照商店官方模板，见下方「PR 标题与正文」节
gh api repos/t8y2/dbx-store/contents/.github/PULL_REQUEST_TEMPLATE.md \
  --jq .content | base64 -d > pr-body.md   # 逐段填好后
gh pr create --repo t8y2/dbx-store --head <你>:<branch> \
  --title "Add <plugin-id>@<version> candidate + publisher <id> + autoUpdate source" \
  --body-file pr-body.md
```

之后：维护者审核 → 签名 workflow 回写 `plugins/`+`catalog/` → 合并上架。fork PR 的 CI 首次可能显示 "no checks reported"（GitHub 对 fork PR 需维护者手动放行），属正常。

**autoUpdate 生效后**（`autoUpdate: true` 的仓库），后续版本只需步骤 1-4：同步 workflow 每小时自动开候选 PR，不再手提。**本仓 autoUpdate 已被 #729 禁用，不适用——每次都走上面的手提流程**（步骤 5-9）。

### PR 标题与正文（必须照商店官方模板）

**反面教训（v0.1.1）**：手提候选 PR 时自造 `## Summary / ## Notes` 结构，缺少维护者按模板逐项核对的披露段落（Permissions、Native sidecar behavior、License、Confirmation），审核信息不完整。商店仓库带官方 PR 模板，**照模板逐段填，不要自创结构**。

**反面教训 2（v0.1.2）**：同一 PR 分支复用到新版本时，只更新了候选文件、标题和正文还停在旧版本（PR 写 0.1.1、分支里是 0.1.2）。**分支每换一个版本，标题和正文必须同步重写**。

```bash
# 取官方模板（结构随商店演进，不要凭记忆拼）
gh api repos/t8y2/dbx-store/contents/.github/PULL_REQUEST_TEMPLATE.md \
  --jq .content | base64 -d > pr-body.md
```

**标题惯例**（全英文；`feat(store): submit …` 是自动同步 PR 的格式，手提不要用）：

| 场景 | 标题 |
|------|------|
| 首次上架 | `Add <plugin-id>@<version> candidate + publisher <id> + autoUpdate source` |
| 后续更新 | `Add <plugin-id>@<version> candidate (<N> platforms)` |
| 带卖点的更新 | `Add <Name> <version> (<一句话亮点>)`，如 `Add io.dbx.remotex 0.1.7 (single-pass upload progress, …)` |

**正文 8 段写法**（模板固定段，一段不能少；优秀范例：dbx-store PR #677、#684、#682；本仓已过审的手提 PR——#719 apiload、#780 activemq——可对照原文）：

| 模板段 | 写什么 |
|--------|--------|
| `## Plugin submission` | Plugin ID / Version / Publisher ID 三行 |
| `## Source repository and tag` | 源码仓库 URL + 不可变 tag（`…/tree/<tag>`）+ 完整 commit SHA + 候选 Release 链接；注明候选由 CI 构建，`release-candidates.json` 的 hash/size 即候选文件所 pin 的值 |
| `## Capabilities and user workflow` | 贡献了什么（workbench / connection-provider / MCP tools / context-menu）、用户怎么建连打开；**更新版**补「自商店当前在架版本以来的变化」（变更条目式） |
| `## Permissions, data access, and network access` | 逐条列 manifest 权限并说明**用途**；网络访问打到哪（用户配置的目标主机/云 API）、凭据如何存放、无遥测声明 |
| `## Native sidecar behavior` | 语言/运行时、子进程、监听端口、文件系统写入、外部命令；**纯前端插件写 "None"** |
| `## License` | SPDX 标识（MIT / Apache-2.0…） |
| `## Homepage or support URL` | 仓库与 Issues 链接 |
| `## Confirmation` | 模板原有 3 个 checkbox **原句**勾选 `[x]`，不改写 |

**Verification 段（加分项，优秀 PR 都有）**——放 Confirmation 之后，用证据说话：

- CI run 链接 + 测试通过数（如 `cargo test` 1521 passed / vitest 3112 passed）
- `node scripts/validate.mjs` 结果（预期只剩官方设计的 awaiting-signing 提示）
- 下载 1 个候选包核对 SHA-256/size 与 `release-candidates.json` 一致；**`release-assets.githubusercontent.com` 不通时**，用 `gh api repos/<owner>/<repo>/releases` 读 asset 自带的 `digest`（服务端 sha256）和 size 与候选文件交叉核对，无需下载（v0.1.2 实测 5/5 匹配）
- 手动冒烟：装包后跑通核心功能（写清测了什么、没测什么）；**没测过的不要写**

**提交前自检**：8 段齐全、全英文、checkbox 已勾、正文不含二进制/密钥/未签名候选 URL、标题不带 `chore(store):`（那是 commit message 格式）。

**审查回应**：维护者评论通常逐项列改动清单——逐条回复 + 证据链接（commit/diff/CI run）；改完分支后用 `gh api repos/t8y2/dbx-store/pulls/<n>/files` 复核 PR diff 仍只含预期文件、行数符合预期（如 plugin-sources 纯插入 +5/−0），确认后再回“可进入 /sign”。

### DNS 屏蔽时的 wrapper（raw.githubusercontent.com 不可解析）

本机（Windows）`raw.githubusercontent.com` DNS 解析失败但 `github.com`/`api.github.com` 正常。此时用传输层 wrapper，**脚本本体零改动**，把 raw URL 映射为本地已推送的工作树文件：

```js
// run-sync-local.mjs，放在 dbx-store clone 根目录
import { readFile } from "node:fs/promises";
import { pathToFileURL } from "node:url";
import path from "node:path";
const REPO_ROOT = process.cwd();
const PLUGIN_ROOT = process.env.PLUGIN_ROOT;   // 插件仓库工作树（已 push，与 tag 内容一致）
const origFetch = globalThis.fetch;
globalThis.fetch = (input, init) => {
  const m = String(input).match(/^https:\/\/raw\.githubusercontent\.com\/[^/]+\/[^/]+\/[^/]+\/(.+)$/);
  if (m) {
    return readFile(path.join(PLUGIN_ROOT, decodeURIComponent(m[1]))).then(
      (b) => new Response(b, { status: 200, headers: { "content-type": "application/json" } }),
      () => new Response("not found", { status: 404 }));
  }
  // 2026-12 实测：node fetch 到 github.com/releases/download 同样不稳；先
  // `gh release download <tag> --pattern release-candidates.json` 拉到本地再映射
  const d = String(input).match(/^https:\/\/github\.com\/[^/]+\/[^/]+\/releases\/download\/[^/]+\/(.+)$/);
  if (d && process.env.LOCAL_RC && d[1] === "release-candidates.json") {
    return readFile(process.env.LOCAL_RC).then(
      (b) => new Response(b, { status: 200, headers: { "content-type": "application/json" } }),
      () => new Response("not found", { status: 404 }));
  }
  return origFetch(input, init);
};
await import(pathToFileURL(path.join(REPO_ROOT, "scripts", "sync-release-candidate.mjs")).href);
```

```bash
PLUGIN_ROOT=<插件仓库路径> [LOCAL_RC=<本地 release-candidates.json>] node run-sync-local.mjs \
  --repository ... --tag ... --release-candidates-url ... --metadata-url ... \
  --output candidates/<id>.json
```

> 前提：`--metadata-url` 指向的文件在本地工作树中存在且与 tag 推送内容一致。

## 本机环境坑（Windows，2026-12 实测）

| 坑 | 现象 | 解法 |
|----|------|------|
| `raw.githubusercontent.com` DNS 不通 | `fetch failed / getaddrinfo ENOENT`；`curl` 静默返回空 | 用上面的传输层 wrapper；或改用 `gh api repos/.../contents/...` 取文件 |
| 本机无 Go 工具链 | 本地 `dbx-plugin package .` 报 `Failed to start Go module setup: program not found` | 正常——打包由 CI 完成（reusable workflow 自带 go-version 输入），本地只做结构/语法验证 |
| `gh repo clone` 后 origin 指向上游 | push 被拒（无权限） | `git remote add fork git@github.com:<你的 fork>.git` 再 push |
| Windows Store 版 python 是占位符 | `python`/`python3` 无法执行 | YAML 校验改用 node 结构检查，或装真实 Python |
| fork PR 无 checks | "no checks reported on the branch" | GitHub 对 fork PR 需维护者首次手动放行，正常等待 |
| CRLF 警告 | `LF will be replaced by CRLF` | 无害；如需统一在 `.gitattributes` 声明 |
| shallow clone 里 rebase 把整仓当新增 | `git show`/rebase 拿不到 parent，按空树算 diff（269 files +48512） | 先 `git fetch --unshallow origin` 再 rebase |
| `release-assets.githubusercontent.com` 下载超时/重置 | `gh release download` / `curl` i/o timeout（DNS/网络被提） | 不用下载：`gh api repos/<o>/<r>/releases` 读 asset 自带 `digest`（服务端 sha256）+ size 做交叉核对 |
| git push SSH 22 被重置、HTTPS 报无凭据 | `Connection reset by ... port 22`；`Invalid username or token` | `gh auth setup-git` 配 credential helper 后走 `git push https://github.com/<o>/<r>.git <branch>` |
| push 被拒：OAuth token 缺 `workflow` scope | `refusing to allow an OAuth App to create or update workflow … without workflow scope` | 改走 SSH 443：`git push ssh://git@ssh.github.com:443/<o>/<r>.git <branch>`（22 被墙但 443 通，实测可用）；或 `gh auth refresh -s workflow` 设备流授权 |
| `api.github.com` 间歇超时 | 同一秒内 `gh`（graphql）报 `connectex: … timed out` 而 REST/curl 却能通；`gh run list` 连挂 | curl `--max-time 20` + 3-5 次 sleep 重试循环；actions 状态改 REST `/actions/runs/<id>` 轮询 |
| `gh repo clone` 中断留下残缺 `.git` | `.git/` 目录在（只有 hooks/logs/objects/refs，缺 HEAD/config），`git: not a git repository` | temp 克隆无独有数据，直接 `rm -rf` 重克隆 |
| `gh pr close` 报 `GraphQL: … does not have the correct permissions to execute ClosePullRequest` | 关不掉他人/bot 开的 PR（如自动同步 PR #714） | 自己作作者的 PR 可以关（#713 实测）；他人/ bot 的只能 `gh pr comment` 留证据请维护者关 |

## 相关资料（官方链接）

- 插件开发文档：https://dbxio.com/cn/docs/plugin-development
- JDBC 插件与数据库驱动（文档内「相关资料」）
- 从源码编译与参与贡献（文档内「相关资料」）
- t8y2/dbx 插件平台源码
- t8y2/dbx-store 官方商店仓库
- Manifest Schema：https://raw.githubusercontent.com/t8y2/dbx/main/plugins/manifest.schema.json
