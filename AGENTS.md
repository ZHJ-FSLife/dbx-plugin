# AGENTS.md — DBX 插件 monorepo 工作指引

本仓库是 DBX 插件的**多插件仓库**（一仓多插件、子目录划分）。给 AI agent 的干活指引；人类读者请看 [README.md](README.md)。

## 仓库地图（改什么去哪）

| 要改的东西 | 位置 | 备注 |
|-----------|------|------|
| 发布 workflow | **仓库根** `.github/workflows/` | ⚠️ 子目录里的 `.github/` **完全不触发**（GitHub 只认根） |
| 插件代码 | `dbx-plugin-<name>/`（每插件一目录） | manifest/ui/backend 都在子目录内 |
| 开发/发布知识 | `.pi/skills/dbx-plugin-dev/` | **发布前先读** `references/packaging-publish.md`（runbook + 环境坑） |
| 商店元数据 | `<插件>/.dbx-store.json` | `icon` 按**仓库根**拼路径：`<子目录>/assets/...`，不是包内相对路径 |
| 打包白名单 | `<插件>/dbx-plugin.toml` `[package].include` | manifest.json 总是被包入 |

## 关键命令

```bash
# 本地调试（独立开发宿主，无需 DBX 桌面端）
cd dbx-plugin-<name> && dbx-plugin dev --path . --port 5190

# 打包 windows-x64（本机）
cd dbx-plugin-<name> && dbx-plugin package .
# → dist/<id>-<version>-<target>.dbxp + .artifact.json

# 打包 linux-x64（CLI 拒绝 cross-target，必须走交叉编译 + 脚本）
cd dbx-plugin-<name>/backend
GOWORK=<go.work> GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o <out>/activemq .
cd .. && python scripts/package-linux.py <out>/activemq
# go.work 必须用 `go work init` + `go work use <backend> <CLI的sdk-root>` 生成
# （CLI 自带 SDK：node_modules/@dbx-app/plugin-cli/sdk-root/...；手写路径可能不被 Go 认可）

# 发版
git push origin main
gh release create vX.Y.Z --repo <owner>/<repo> --title "..." --notes "..."
gh run watch <run-id> --repo <owner>/<repo> --exit-status   # 等 CI 5 平台构建

# 验证产物
gh release view vX.Y.Z --json assets --jq '.assets[] | "\(.name) \(.size)B"'
gh release download vX.Y.Z --pattern release-candidates.json --dir <tmp> --clobber
```

## 硬红线（违反会造成不可逆后果）

1. **`.dbxp` / `dist/` 不进 Git**——安装包不是源码
2. **旧 Release 资产不可覆盖**——任何字节变化必须递增 `version` 发新 Release
3. **同 ID 同版本不可替换**——`manifest.id` 发布后不可改，`version` 只增不改
4. **dbx-store 的 `plugins/` 和 `catalog/index.json` 不手改**——只有签名 workflow 写它们；候选 PR 里 `catalog/index.json` 的 validate 副产物要 `git checkout --` 还原
5. **官方商店不碰签名**——不 `keygen`、不填 `signingKeyId`、不伪造 `verified`
6. **发布/上架走 skill**：`.pi/skills/dbx-plugin-dev/references/packaging-publish.md` 有完整 runbook，不要凭记忆拼流程
7. **对外/不可逆动作先列清单等确认**（创建 Release、向 t8y2/dbx-store 提 PR）

## 分支流程（2026-12 起，用户定的规矩）

1. **更新与新增（新插件、新功能、对既有插件的修改）都不直接提交 main**：先开 `feat/<名称>` 分支（如 `feat/apiload`），在分支上开发、提交
2. 经**用户确认没问题**后才合回 main（merge 或 ff），之后才能继续发版流程
3. main 只接受：已确认的 feat 合并、已确认的文档/skill 维护提交、发版提交（`chore: release …`）

## 发布流程速查

```
bump manifest.version → commit + push → gh release create vX.Y.Z
→ CI（release-<插件>.yml，working-directory 指子目录）构建 5 平台 + release-candidates.json
→ 首次：手提 dbx-store PR（candidates/ + publishers/ + plugin-sources.json 注册）
  之后：autoUpdate 每小时自动开候选 PR——⚠️ 本仓 metadataPath 指 activemq，
  apiload 的自动候选会带错元数据（#714 实锤）：apiload 发版必须手提并处理撞车的自动 PR
→ 维护者审核 + Ed25519 签名 → 合并上架
```

- **发版前必查：Go sidecar 自报版本 = manifest.version**——CLI 不注入版本（`go build` 只有 `-trimpath`，无 `-ldflags -X`），硬编码 `Version:` 只 bump manifest 会全平台被拒载（v0.1.1 事故）；本插件 `backend/version.go` 启动时读包内 manifest.json，`cd dbx-plugin-activemq/backend && go test ./...` 守护

- Tag 惯例：单插件期间 `v0.1.0`；**第二个插件起必须加前缀**（如 `activemq-v0.2.0`），tag 是仓库级资源
- workflow 触发条件 `if: startsWith(tag, 'v')`，加前缀后需同步调整
- 多插件同步限制：`plugin-sources.json` 按仓库注册、每仓只取最新一个含 `release-candidates.json` 的 Release——加第二个插件前先与 dbx-store 维护者确认注册方式

## 已知环境坑（本机 Windows 实测，2026-12）

| 坑 | 解法 |
|----|------|
| `raw.githubusercontent.com` DNS 不通；node fetch 到 `github.com` 超时（`gh`/curl 正常） | dbx-store 脚本用传输层 wrapper 把 URL 映射到本地文件（gh 下载 release 资产 + 插件工作树当 raw）；脚本本体零改动，见 packaging-publish.md |
| `proxy.golang.org` 不通 | 不影响——`dbx-plugin package` 用 CLI 自带 SDK + GOWORK，不走模块代理 |
| 本机 python 是 Store 占位符（exit=49） | 真实 Python 在 `%LOCALAPPDATA%\Programs\Python\Python312\python.exe` |
| `gh repo clone` 后 origin 指上游 | `git remote add fork git@github.com:<你的 fork>.git` 再 push |
| fork PR 无 checks | GitHub 对 fork PR 需维护者首次手动放行，正常 |
| **ActiveMQ 重复行** | `destinationType=Queue` 通配搜索会匹配 producer/consumer MBean（带 `endpoint=`）；后端已按 `endpoint=` 过滤 + 按 name 去重——新增列表查询时保持这两个防御 |

## 版本历史约定

- 提交信息：`feat:` / `fix:` / `chore:` / `docs:` 前缀，正文说明根因而非表象
- 发版提交：`chore: release vX.Y.Z`（同时改 manifest.version + .dbx-store.json releaseNotes）
