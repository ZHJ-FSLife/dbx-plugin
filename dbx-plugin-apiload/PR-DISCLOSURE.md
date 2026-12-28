# dbx-store PR 披露预写（提交候选时按模板逐段填空）

> 模板：`t8y2/dbx-store/.github/PULL_REQUEST_TEMPLATE.md`（8 段，一段不能少）。
> 用法：发版后把 `<...>` 占位换成实际值，`gh pr create --body-file` 提交。
> 事实依据均已在本插件开发/验收中验证（测试与冒烟记录见下）。

## Title

```
# 更新版（常用）：
Add com.zhjfs.apiload@<version> candidate (5 platforms)
# 真正的首次上架才追加：+ publisher zhjfs + autoUpdate source
# （本仓 autoUpdate 已被 dbx-store#729 禁用，后续版本不会再带上这两项）
```

## Body

```markdown
## Plugin submission

- Plugin ID: `com.zhjfs.apiload`
- Version: `<version>`
- Publisher ID: `zhjfs`

## Source repository and tag

- Repository: https://github.com/ZHJ-FSLife/dbx-plugin
- Tag: `apiload-v<version>` (commit `<full-sha>`)
- Release (unsigned candidates + `release-candidates.json`): https://github.com/ZHJ-FSLife/dbx-plugin/releases/tag/apiload-v<version>

`candidates/com.zhjfs.apiload.json` pins all five target artifacts (darwin-arm64, darwin-x64, linux-arm64, linux-x64, windows-x64) to the hashes/sizes in that release's `release-candidates.json`.

## Capabilities and user workflow

API Load Test turns a pasted curl command into a load test inside DBX:

- **Scenario**: paste one or more curl commands (`-X/-d/-H/-u/-k/-b/--url`), parse into an editable request sequence; unsupported flags produce explicit warnings, never silent drops.
- **Load**: VU-based closed-loop model with four profiles (fixed / ramp-up / spike / peak), 200ms control loop, duration 1s–3600s, VU 1–10000.
- **Live view**: RPS, p95 and error-rate curves pushed as 1Hz aggregated events (`apiload.tick`); the UI never receives per-request events.
- **Results**: threshold verdict (p95 / error rate, red/green with reasons), log-bucket latency histogram (percentile interpolation error <5%, verified against exact values), error breakdown (timeout/connect/4xx/5xx/other), status distribution, TOP slow/failed samples.
- **History**: last 20 runs stored in `host.storage` as full summaries (size-aware trimming under a 180KB budget; single-value cap is 256KiB); rows replay the full results view; baseline diff compares against the last passing run.

First-listing only: the PR also adds `publishers/zhjfs.json` and registers the monorepo source in `automation/plugin-sources.json` (`metadataPath` in the plugin subdirectory). For updates, submit only `candidates/com.zhjfs.apiload.json` — `autoUpdate` is disabled for this repo (dbx-store#729), so the candidate PR is always opened by hand.

## Permissions, data access, and network access

- Manifest permissions: `host.events` (forwarding the sidecar's 1Hz aggregated metric events to the workbench UI) and `host.storage` (persisting up to 20 run summaries, ~180KB budget). No connection, filesystem, clipboard or AI permissions.
- Outbound network: HTTP(S) requests **only** to targets the user pasted and explicitly confirmed in a quantified start dialog (targets, VU×duration impact, authorization checkbox). No default, hardcoded or telemetry endpoints; example placeholder uses RFC 2606 `example.com`.
- Credentials: `-u user:pass` is converted to an in-memory Authorization header for the run; it is never written to storage, events, logs or sidecar stdout. Failure samples keep at most 512B of response body (trimmed to 256B when persisted).
- TLS: skipping certificate verification (`-k`) is an explicit per-run option, off by default, and is called out in the confirmation dialog.
- The plugin persists no query results or target data beyond the run summaries above.

## Native sidecar behavior

Yes — a Go executable `bin/dbx-plugin-apiload`, built per platform by the official reusable release workflow:

- Communicates with the UI over stdio JSONL (DBX sidecar protocol); opens **no listening ports** and spawns **no child processes or external commands**.
- Filesystem: reads only its packaged `manifest.json` at startup (version identity, `backend/version.go` + unit test guard); writes nothing.
- Load generation: goroutine worker pool (≤ VU workers), keep-alive connection pool sized to the peak VU, in-process histogram; in-flight requests are cancelled on stop and are not counted as traffic.
- Measured on the dev machine (Windows x64, Go 1.23, loopback target, `TestCapacitySmoke`): 88,384 average RPS at VU=200 (266,669 requests, 0 errors) — engine headroom, not a claim about remote targets.

## License

Apache-2.0 (LICENSE file at repository root).

## Homepage or support URL

https://github.com/ZHJ-FSLife/dbx-plugin

## Confirmation

- [ ] The candidate packages are unsigned and match the disclosed source tag.
- [ ] I have not included private keys, tokens, credentials, or proprietary data.
- [ ] The candidates are listed in `candidates/com.zhjfs.apiload.json`; `plugins/` and `catalog/` were not edited manually.

## Verification

- Backend: `GOARCH=amd64 go test ./...` — 21 tests green (histile percentile accuracy <5% vs exact values on uniform and long-tail distributions, 4 profile shapes, validation matrix, end-to-end run/5xx/connect-failure/early-stop, version-identity guards).
- curl parser: 17 standalone cases (quotes, escapes, line continuations, multi-command split, unsupported-flag warnings, error paths) + `node --check` on the extracted UI script.
- Integration: `dbx-plugin dev` smoke — build → `plugin/initialize` identity `com.zhjfs.apiload@0.1.0` matches manifest → UI served; manual browser runs against a loopback target (parse → confirm → live curves → verdict → history replay).
- Packaging: `dbx-plugin package .` → `.dbxp` unpacked and checked (new UI present, no template leftovers, sidecar binary + manifest + checksums intact).
- Release workflow run `<run-id>` for tag `apiload-v<version>` (commit `<sha>`): all five targets green.
- Candidate hashes cross-checked against the GitHub release assets' server-side `digest` (sha256) and size: 5/5 match.
- `node scripts/validate.mjs` on this branch: `<N>` metadata files validated; only the expected `open candidate(s) awaiting DBX Store signing` state remains.
```
