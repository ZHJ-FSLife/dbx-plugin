# 创建工程与代码结构

> 来源：官方文档「创建插件」「插件由哪些部分组成」「构建候选包」「本地调试和验证」。

## 技术栈

| 层 | 技术 |
|----|------|
| 构建/CLI | `@dbx-app/plugin-cli`（npm 全局安装，自动选平台预编译二进制，携带匹配版本的 Rust/Go 插件 SDK；无需 Rust/克隆 DBX 源码） |
| 前端 UI | 原生 HTML 或自接 Vue/React；Svelte 模板为 Svelte 5 + Vite |
| 构建工具 | Svelte 模板用 Vite（必须 `base: "./"`）；webpack 项目设 `publicPath: "./"` |
| 原生 Sidecar | Rust（SDK 支持 JSONL + framed transport）或 Go（SDK 当前只支持 JSONL），实现 DBX JSON-RPC 协议 |
| 运行时宿主 | DBX Host（Web / Docker / 桌面端）；UI 沙箱为 opaque origin |
| CI | GitHub Actions `plugin-release.yml`：按平台构建候选包并合并出 `release-candidates.json` |
| 打包格式 | `.dbxp`（安装包）+ `.artifact.json`（target/url/sha256/size 元数据） |

## 创建新工程

```bash
npm install --global @dbx-app/plugin-cli
dbx-plugin --help
# 或免安装：
npx @dbx-app/plugin-cli create my-ui-plugin --template frontend
```

四种模板：

| 模板 | 命令 | 适用 |
|------|------|------|
| frontend | `dbx-plugin create my-ui-plugin --template frontend` | 纯前端、跨平台；原生 HTML 或自行接入 Vue/React |
| svelte | `dbx-plugin create my-svelte-plugin --template svelte` | Svelte 5 + Vite、跨平台 |
| rust | `dbx-plugin create my-rust-plugin --template rust` | Rust Sidecar + 前端 |
| go | `dbx-plugin create my-go-plugin --template go` | Go Sidecar + 前端 |

别名：`--backend none|svelte|rust|go` 等价于模板；`--language rust|go` 为兼容别名。
CI/脚本跳过交互向导（`--yes`）：

```bash
dbx-plugin create my-plugin \
  --template svelte \
  --id com.example.my-plugin \
  --name "My Plugin" \
  --publisher example \
  --description "A DBX plugin." \
  --version 0.1.0 \
  --yes
```

生成项目后在**自己的插件源码仓库**开发、测试、维护版本记录；不要为发布普通插件把源码复制进 t8y2/dbx。

## 工程结构

```
my-plugin/
├── manifest.json              # 运行时契约：身份、版本、权限、入口、Contributions
├── dbx-plugin.toml            # [package].include 打包白名单；[dev] 构建/监听命令
├── assets/                    # 插件图标等静态资源
├── ui/                        # 沙箱工作台前端，通过 Host API 与 DBX 交互
├── backend/                   # 可选原生 Sidecar（frontend 模板没有此目录）
├── .github/workflows/
│   └── plugin-release.yml     # GitHub Release 工作流：按平台构建候选包，合并出 release-candidates.json
└── dist/                      # 构建输出（.dbxp、.artifact.json），不提交 Git
```

## dbx-plugin.toml

```toml
[package]
include = ["manifest.json", "dbx-plugin.toml", "assets", "ui"]   # 打包白名单（示意）

[dev]
ui_build  = ["npm", "run", "build"]
ui_watch = ["npm", "run", "build:watch"]
```

- `ui_watch` 命令必须在**一次完整成功构建后**输出独立一行 `DBX_UI_BUILD_SUCCESS`，开发宿主才重载 UI；不要在失败路径或无条件退出钩子中输出该标记。

## 构建与调试命令

```bash
# 构建（Svelte 模板；输出到 ui/，成功输出 DBX_UI_BUILD_SUCCESS）
cd my-svelte-plugin
npm install
npm run build

# 打包候选包（插件项目根目录）
dbx-plugin package .
# → dist/<plugin-id>-<version>-<target>.dbxp
# → dist/<plugin-id>-<version>-<target>.artifact.json
dbx-plugin package . --target universal --output-dir dist \
  --artifact-url https://downloads.example.com/my-plugin.dbxp

# 本地调试（独立开发宿主，不启动 DBX 桌面端）
dbx-plugin dev --path . --port 5190
dbx-plugin dev --path . --data-dir /tmp/my-plugin-dev   # 开发数据移出项目目录
# --port 0 或端口占用时自动选可用端口
```

打包规则：
- 前端-only 默认 `universal` target；Rust/Go 默认当前平台 target（含原生 Sidecar 的插件需按 OS+CPU 分别构建）
- CLI 只打包 `[package].include` 声明的目录；拒绝符号链接、越界路径、`.dbx-dev`、过大的文件和不安全输出位置
- 不要把 `dist/` 或开发数据再次作为输入目录

开发宿主诊断日志（脱敏，内存保留最近 500 条）：

```bash
curl -sS 'http://127.0.0.1:5190/api/diagnostics?after=0&limit=100&level=error'
# 后续请求用响应里的 nextAfter 和 instanceId
```

调试页可切换语言、主题、自动重载和日志面板；密码、Token、Manifest Secret 字段会脱敏。
`.dbx-dev/` 可能包含明文凭据，**必须加入 .gitignore**。

## 前端构建注意事项

- UI 必须构建为包内静态资源；不要把 Vite dev server 或 CDN 脚本地址写入发行包
- 懒加载/代码分割：宿主把入口脚本内联，其余资源经 `dbx-plugin://localhost/<插件id>/<ui.root内相对路径>` 寻址（WebView2 为 `http://dbx-plugin.localhost/<插件id>/…`）；Vite `base: "./"`、webpack `publicPath: "./"`，绝对路径 `/assets/…` 会 404
- `<link rel="stylesheet">` 指向 ui.root 内部时宿主会替换成 `<style>`；自带 disabled 样式表需加载后自己 `sheet.disabled = true`
- 主题：用 DBX 注入的 `--color-*`、`--radius-*`、`--font-*` CSS 变量；监听 `dbx-plugin-env` 事件响应语言/主题变化
- 全屏：用 `document.fullscreenEnabled` 特性检测，false 时退化为页内最大化布局
- 沙箱里 `localStorage` 直接抛错、原生 `alert/confirm` 不可用（用插件自己的对话框组件）

## 本地验收清单

- 关闭未使用的权限，manifest 权限与实际调用一致
- 空配置、错误凭据、超时、断网、Sidecar 重启分别测试失败路径
- 浅色/深色主题 + zh-CN/en；不依赖宿主翻译插件 UI
- 重新连接、关闭工作台、重复打开同一工作台、context 为空
- 检查包内所有资源路径、可执行文件权限、最终包不含不应发布的文件
