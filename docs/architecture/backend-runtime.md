# 服务端运行时与持久化

本文件拥有 Go 服务端的装配顺序、探针与就绪、启动/关闭、执行准入、SQLite 持久化与迁移边界；HTTP 端点语义归 [HTTP API](../api/http.md)，Core/ADB/通知边界归[后端外部集成](backend-integrations.md)。

## 装配顺序

`apps/server/internal/app.Run` 是唯一组装根，顺序不可拆：

1. `config.Load` 只在此层从环境变量读取配置并校验：端口、预览 UDP 端口、Host/token 边界、HTTPS 证书对、维护目录，并识别被忽略的旧 `LA_PLUMA_WEBRTC_*` 变量供启动日志提示；CLI 子命令 `core`/`resource` 不启动服务。
2. `--recover` 直接进入仅回环静态恢复页；普通启动先准备数据目录、获取 `<LA_PLUMA_DATA_DIR>/server.lock` 单实例锁，再记录 `startup-state.json`（连续 3 次启动失败后进入恢复模式，稳定运行 60 秒或正常退出清除）。
3. 解析 Core/资源 active 指针（不存在时回退 `LA_PLUMA_CORE_DIR`/`LA_PLUMA_RESOURCE_DIR`），开启 SQLite 并运行 goose 迁移（首次启动自动迁移并写 pre-migration 备份、报告、校验）。迁移失败恢复备份/拒绝启动，写 `recovery-state.json`。
4. 打开长期存活的 MaaCore（缺失/损坏记录 warning 并返回 unavailable，不阻止 HTTP 启动）；启动时将非终态 Run 转 `interrupted`（`recovery.source=server_restart`、`deviceState=unknown`），不自动续跑。Core/资源更新在维护 Job 内关闭旧 Session、卸载旧库并打开新 Core，进程不退出。
5. 装配 Device/Run/Profile/Plan/Config/Data/Training/Copilot/Infrast/Notification/Maintenance/Preview 服务、调度器与 Huma API；设备状态初始 `unknown`，启动后后台自动对账并重试，探活截图成功即置 `idle` 并打开调度准入；Run 创建不等待对账，执行前按 profile 确保 Core 连接。
6. 监听 HTTP/HTTPS 并置 ready；关闭时按维护任务、调度器、Run 收尾、HTTP、预览、Core 的顺序在超时预算内释放；维护更新不再触发进程退出。

## 中间件与路由顺序

`httpapi.New` 在 chi 上挂载中间件，顺序固定：请求 id（并记录 Host 供预览媒体候选使用）→ 访问日志 → panic 恢复 → 安全头（`nosniff`/`Referrer-Policy`/`X-Frame-Options`，`/api` `no-store`，`/game-assets` 同源 CORP）→ CORS（默认关闭，显式 allowlist）→ Host 边界（无 token 本地模式）→ 鉴权与角色检查 → 限流。随后注册 `/health`、`/readiness`、`/api/openapi.json`、`/game-assets/{kind}/{file}`、Huma `/api/...` operation 与静态 catch-all；`/webrtc-signaling/*` 仅作为保留前缀返回 problem+json 404。新增 API 必须经 `registerOp` 声明 operationId、角色、安全级别与幂等属性，启动自检会核对 operationId 唯一与 OpenAPI 计数一致。

- **探针**：`/health` 200 `{"status":"ok"}` 不探测设备或外网；`/readiness` 仅在服务已监听、Core 可用且设备已对账（`idle`）时 200 `{"status":"ready"}`，否则 503 `{"status":"not_ready"}`。二者 `Cache-Control: no-store`，不受 token 约束；设备离线不改变已验证状态；设备在线时启动后自动对账，手动 `POST /api/device/reconcile` 同样生效；Core 会话故障或维护重载期间设备回到 `unknown`，关闭调度触发与 readiness。响应不含路径/凭据/底层错误。
- **静态资源**：前端 `dist` 由 `//go:embed all:web/dist` 内嵌，`scripts/prepare-web-dist.mjs` 在构建前同步；仅 `/api`、探针、`/game-assets` 与旧 `/webrtc-signaling` 为保留前缀，其余无扩展名路径回落 `index.html`。`index.html`/`sw.js`/manifest 为 `no-cache`，`assets/*` 为一年 immutable；CSP 从 index 的内联脚本/样式 hash 计算并保留 `style-src-attr 'unsafe-inline'`、`frame-ancestors 'none'`。base path 模式下根路径 `/` 返回 problem+json 404。
- **实时预览**：同源 `POST /api/device/preview/sessions` 与 `DELETE /api/device/preview/sessions/{sessionId}` 由 `PreviewService` → `adapters/preview.Gateway` 处理；Pion WebRTC UDP port 在启动时绑定并共享，绑定失败不阻止进程启动但 live 状态 `note` 与接口 503 明确提示，快照保持可用；旧 `/webrtc-signaling` 登录/连接端点已删除。

## 持久化

- 唯一应用状态库是 `<LA_PLUMA_DATA_DIR>/state.db`（`modernc.org/sqlite` 单写连接、WAL 若文件系统不支持则回退 DELETE、`synchronous=FULL`、`foreign_keys`、`busy_timeout`、写探针与 `quick_check`）。`goose_db_version` 是唯一 schema 版本源，前向迁移 v1–v6 冻结：v1 SQL 位于 `internal/adapters/sqlite/migrations/`，v2–v6 Go migration 注册在 `internal/adapters/sqlite/migrate.go`，导入逻辑在 `internal/adapters/sqlite/legacy/`；任何版本不可回改。
- 旧 JSON 只读、不移动、不改写；唯一例外是 v3 回放成功后清理 `.execution-profiles-migration.json`。迁移前备份 `state.db`（`VACUUM INTO`）及旧数据/`MAA_CONFIG_DIR` 文件到 `<LA_PLUMA_DATA_DIR>/backups/pre-migration-*`，失败恢复备份并写 `recovery-state.json`；报告写 `migration-report.json`（steps、skipped/quarantined、fieldDrops、warnings、校验和）。坏输入分类为 recovery 或 quarantine，不静默迁空。详见[迁移手册](../guides/migration.md)。
- 表覆盖 `profiles`、`plans`、`plan_profiles`、`plan_schedules`、`runs`、`run_events`、`idempotency`、`settings`、`drop_records`、`recognition_snapshots`、`copilot_progress`；`profiles.active` 至多一行且至少一 profile 时恰好一行（迁移校验）。`runs` 状态变更、`revision` 与 `run_events.seq` 同源事务写入；`paused` 是服务端持久状态，关闭页面/断网不会自动完成或重启续跑。
- `settings` 对外 namespace 固定 `ui`/`automation`/`notifications`/`preview`/`maintenance`，另存内部 `training`、`daily_task_marks`（写入后排除 API 直接访问）；`revision` 乐观并发，冲突返回 `config.revision_conflict`/`training.revision_conflict`。凭据（token/CDK/通知密钥等）只存设置文档，不进日志/诊断/错误体。
- 大型 Run 结果超过 1 MiB 外置到 `<LA_PLUMA_DATA_DIR>/results/<runId>.json.gz`，`runs.result_ref` 记录相对路径/大小/SHA-256；不影响终态。日志写有界内存 ring（5000 行）与每 Run JSONL `<LA_PLUMA_DATA_DIR>/logs/<runId>.jsonl`（保留 7 天/500 MB），不写数据库大字段；`/api/logs?runId=` 读 JSONL，其余读 ring。
- 文件系统必要对象：Copilot 导入文件、基建排班 `MAA_CONFIG_DIR/infrast/*.json`、参考数据、日志、结果外置文件与旧数据迁移输入；不生成 profile TOML 与临时任务文件。账户数据路径经 profile 目录服务解析，不手拼路径。备份范围与回滚见[迁移手册](../guides/migration.md)。

## 健康、恢复与关闭

- 恢复页 `--recover` 及自动 crash-loop 仅绑定 `127.0.0.1:$PORT`，静态展示错误码、失败步骤、备份路径、迁移报告与数据目录；不提供业务 API、不调用 Core/ADB。`startup-state.json` 记录尝试次数与最近错误；修复后删除该文件重启即可退出恢复模式。
- 关闭/维护信号触发优雅收尾：维护 Job 在进程内完成 Core/资源重载，不请求退出；普通 SIGINT/SIGTERM 等待 Run 收尾、HTTP 关闭、预览资源释放、Core 关闭；异常 kill 由下次启动恢复为 `interrupted`。
- 实例锁保证同一数据目录只有一个服务进程；多进程共用数据目录与设备不在支持范围内。设备执行按 `deviceKey` 串行并以全局 Core 队列排序，单 Core 实例意味着不同设备也会串行（已接受的能力约束）。
