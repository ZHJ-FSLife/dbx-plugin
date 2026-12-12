# API Load Test（com.zhjfs.apiload）

粘贴一条 curl 命令，直接对接口做压力测试——DBX 里的轻量版 Postman 性能测试：
虚拟用户、负载曲线、实时指标、阈值判定、历史基线对比。

A lightweight, Postman-style API load test inside DBX: paste a curl command,
pick a load profile, watch live metrics and get a pass/fail verdict.

## 功能（Features）

- **curl 粘贴即场景**：`-X/-d/-H/-u/-k/-b/--url`，多条命令组成顺序场景
- **VU 负载模型**：fixed / ramp-up / spike / peak 四种曲线，200ms 控制环
- **实时三曲线**：RPS、p95、错误率（sidecar 1Hz 聚合经 `host.events` 推送，手写 canvas）
- **结果八件套**：阈值红绿判定、对数分桶直方图（误差 <5%）、错误五分类、
  状态码分布、TOP 慢/失败样本、基线对比
- **历史回看**：`host.storage` 存最近 20 次完整 summary（180KB 体积预算按量裁剪），
  点行回放详情
- **安全护栏**：启动前量化确认（目标 + VU×时长 + 授权勾选）、零默认目标、
  `-k` 显式勾选默认关、凭据仅内存

## 开发（Develop）

```bash
dbx-plugin dev --path . --port 5190      # 浏览器开发宿主，无需 DBX 桌面端
GOARCH=amd64 go test ./...               # 后端 21 项测试（引擎/直方图/曲线/版本身份）
dbx-plugin package .                     # → dist/<id>-<version>-<target>.dbxp
```

注意（本机环境）：

- 本机 Go 是 32 位（windows/386），SDK 在 386 下编译不过——**所有 go 命令加 `GOARCH=amd64`**
- `go.work`（引用 CLI 自带 SDK 的绝对路径）为本机生成、不进 Git，重生成方法见仓库 `AGENTS.md`
- 改了 `ui/` 或 `backend/` 后必须重新 `package` 才反映到 DBX 客户端；
  浏览器 dev 宿主实时读盘，两边容易脱节

## 发布（Release）

- Tag 前缀 **`apiload-vX.Y.Z`**（monorepo 第二插件，tag 是仓库级资源）
- 根 workflow：`.github/workflows/release-apiload.yml`（`startsWith(tag, 'apiload-v')` 触发，
  `working-directory: dbx-plugin-apiload`，5 平台矩阵）
- 发版流程与商店 PR 披露见 `.pi/skills/api-load-test/` 与仓库 `AGENTS.md`

## 开发基线（Skill）

需求矩阵、引擎契约、审查护栏固化在本目录 `.pi/skills/api-load-test/`：

- `SKILL.md` — 角色/已定决策/工作流/NEVER 台账
- `references/features-baseline.md` — Postman 对标 7 板块功能矩阵 + 护栏 G1-G6
- `references/engine-design.md` — RPC/事件契约、负载曲线、指标计算、存储 schema

## License

Apache-2.0 — 仓库根 [LICENSE](../LICENSE)。
