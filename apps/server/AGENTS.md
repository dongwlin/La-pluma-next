# Go 服务端开发指南

本指南适用于 `apps/server/` 下的 Go 服务端骨架与后续阶段实现；公开契约以仓库文档为单一事实来源，本文件只承载该目录的分层、执行、持久化与验证边界。

## 分层与所有权

- 模块是独立的 Go module，经根 `go.work` 串联；入口 `cmd/server/main.go` 只解析参数并调用 `internal/app`。
- `internal/app` 是唯一组装根：配置装配、实例锁、迁移、恢复模式、信号与关闭顺序；其他包不得同时依赖 `adapters` 与 `httpapi`/`usecase`。
- 依赖方向固定为 `cmd/server → app`；`app → httpapi/usecase/adapters/infra`；`httpapi → usecase → domain`；`adapters → usecase + domain + infra`；`usecase → domain + infra`；`domain → 标准库 + infra 纯工具`；`infra → 标准库`。
- `domain/run` 是 Run/Step 状态与终态判定的唯一所有者；`usecase` 只编排状态迁移、设备租约、Core 调用与投影。HTTP、Core 回调、子进程状态都不是完成信号。
- `domain/*` 不 import `net/http`、`database/sql`、`github.com/uptrace/bun`、`os/exec`、`adapters`、`usecase`、`httpapi`、`app`；`usecase` 不 import `adapters`、`net/http`、`httpapi`、`app`；`httpapi` 不直接读写 DB、Core 或 ADB。
- `os.Getenv`/`LookupEnv` 只允许出现在 `internal/infra/config`；`os/exec` 只允许在 `adapters`；`cmd/archcheck` 是开发期工具（不进镜像、自身不受治理），用 `go list` 与 AST 检查这些规则及 adapter 互斥。
- 单文件软上限 500 行；超过先拆文件，不先拆包。`_test.go` 不入库；一次性验证脚本放仓库外，结论写入交付说明。

## 执行与 CorePort

- `usecase.CorePort` 是消费者侧端口；`adapters/maacore` 经 `packages/maa-go` 维护一个长期 `Core`/`Session`：Open 加载基础资源，首次连接 PlayCover 时向同一 Core 追加加载 `platform_diff/iOS`，按 profile 连接参数重建 Session；维护 Job 可在同一进程内关闭 Session、卸载旧库并重新打开 Core/资源，事件与故障通道保持稳定，重载期间关闭执行准入并等待在途 Run 排空；事件泵只转发 `Event` 副本，Session fault 会标记 Core 毒化并通知设备服务；`adapters/adb` 负责 ADB 探活、`exec-out screencap -p` 截图与 `adb devices`/本地端口发现；`adapters/emulator` 负责 Waydroid/PlayCover 运行时启动、停止与发现；`adapters/files` 负责每 Run JSONL 日志、MAA 配置目录相对任务文件解析与只读干员/游戏资源读取。不得在生产路径保留 fake Core 实现。
- `runs.state` 八状态与 `Step` 七状态以 `domain/run` 为准：终态不可变，重复终态幂等，越级冲突；`queued → running` 与 `start_intent=1` 同事务；终态或启动恢复清 0。
- 一次只 append/start 一个 Core task；成功来自 `TaskChainCompleted` 加 idle 屏障，`AllTasksCompleted` 只是辅助。停止保留 `now`/`afterCombat` 意图、`stopping` 幂等、`stop-before-start` 屏障与 remaining `not_started`；启动时所有非终态 Run 转 `interrupted`，不自动续跑。
- `run_events.seq` 与 `runs.revision` 同源：state/terminal 事件与 Run 行同事务写入；progress 不改变终态。结构化日志写内存 ring 与每 Run JSONL（`<LA_PLUMA_DATA_DIR>/logs/<runId>.jsonl`，保留 7 天/500MB），不写 DB 大字段；`/api/logs?runId=` 读取 JSONL 历史，其余查询读取实时 ring。
- 设备执行权按解析后的连接地址派生的 `deviceKey` 分片（Waydroid 固定 `waydroid`，PlayCover 使用解析后的 PlayTools 地址）；同设备 busy 同步 `409 execution.busy` 且不消耗幂等键；进程内全局 Core FIFO 队列按 `admit_seq` 严格排序。
- 设备状态只有 `idle`/`unknown`：启动与 Core 会话故障后为 `unknown`，启动后后台自动对账并每 5 秒重试直至成功或退出；维护重载期间强制 `unknown` 并关闭调度/readiness，结束后重新触发对账；`POST /api/device/reconcile` 可手动触发，ADB 预设做探活/截图，Waydroid 解析运行时会话 IP，PlayCover 以运行时 TCP 状态判定（不调用 Core）后置 `idle`；`POST /api/device/connect` 负责 Core 连接并在成功后置 `idle`；对账成功前 `/readiness` 503 且调度触发关闭，但 Run 创建/执行不依赖手动对账；`GET /api/device/screenshot` 返回 PNG（PlayCover 预设 503），`GET /api/device/discover` 需要 execute 角色并汇总 ADB/本地端口/运行时发现项且不启动运行时。Run 执行连接前按 profile 预设在服务端按需启动 Waydroid/PlayCover 并解析地址；CloseDown 步骤结束后按 profile `connection.runtimeStop=onCloseDown` 停止对应运行时（默认 `never`）。
- 调度器 `usecase.Scheduler` 使用 `robfig/cron/v3`：按 `Plan.timezoneProfileId`（缺省计划首 profile）的 clientType 时区注册 `plan_schedules` 的启用时间点，`pausedTimes` 不注册；启动重建注册但不启动时钟，设备 reconcile 后才接受触发；创建/更新/删除 plan 或 profile 变更后对账，注册失败写 `last_error`，触发复用 `run_daily_chain` 幂等并按 `cron:<slot>` 去重，失败只记日志不补跑。周计划/每日一次在编译期按 `taskFlow.daysOfWeek`/`dailyOnce` 与 `daily_task_marks` 判断，成功事实只写内部 `daily_task_marks`（保留最近 35 个游戏日），跳过项进入 result/progress 的 `skipped` + `reason`。

## 持久化与迁移

- 唯一应用状态库是 `<LA_PLUMA_DATA_DIR>/state.db`（`modernc.org/sqlite` + Bun，单写连接，WAL/synchronous=FULL/foreign_keys/busy_timeout）。`goose_db_version` 是版本真相，前向迁移 v1–v6 已冻结在 `internal/adapters/sqlite/migrations` 与 `legacy`。
- 旧 JSON 只读、不移动、不改写；唯一例外是 v3 回放成功后删除 `.execution-profiles-migration.json`。迁移先备份（`VACUUM INTO` + 旧文件副本/校验和），失败恢复备份并拒绝启动；`--recover` 只绑回环显示静态恢复页，不提供业务 API。
- 迁移报告写 `<LA_PLUMA_DATA_DIR>/migration-report.json`，格式与字段归属按已冻结的迁移契约实现；坏输入分类为 recovery 或 quarantine，不静默迁空。`settings` 仅存 `ui`/`automation`/`notifications`/`preview`/`maintenance`（API）与内部 `training`/`daily_task_marks`；`profiles.active` 至多一行且至少一 profile 时恰好一行。
- 结果超过 1 MiB 外置到 `results/<runId>.json.gz` 并记 `result_ref`，结果体积不改变终态。

## HTTP 与安全

- 唯一 HTTP 栈为 chi + Huma v2：Huma 注册 `/api/...` 完整路径；`GET /api/openapi.json` 由 Huma `OpenAPI()` 生成，是契约源。operationId 唯一、OpenAPI 计数与注册数一致、chi 路由存在在启动时自检。
- `2xx` 返回裸资源；错误统一 `application/problem+json`（RFC 9457），`errors[]` 只含 `pointer/code/message`，不得回显请求值；Huma 的 `NewError` 与 `NewErrorWithContext` 均已覆盖，`detail`/`message` 也不回显原始值。
- 默认只绑 `127.0.0.1`；非回环必须配置 `LA_PLUMA_TOKEN`/`LA_PLUMA_TOKENS`/`LA_PLUMA_TOKEN_FILE`，角色仅 `admin`/`execute`/`read`，常量时间比较；无 token 本地模式还需回环 RemoteAddr、字面回环 Host、无转发头，`--allow-local-admin` 才放开代理。默认不挂 CORS，显式 allowlist 不带 credentials；`/api` 响应 `no-store`。
- `Idempotency-Key` 对 `POST /api/runs`、`POST /api/profiles/{profileId}/execute` 与 `POST /api/plans/{planId}/execute` 必填，作用域按 tokenId/profileId 或 planId/planRevision 隔离；`dryRun` 只返回预览不落库；`medicine>0`/`stone>0` 需 `allowResourceConsumption` 与 admin 并写审计日志（计划或配置任务流编译出资源消耗步骤时执行同样要求 admin）。
- 设备端点 `/api/device`、`/api/device/reconcile`、`/api/device/connect`、`/api/device/discover`、`/api/device/screenshot` 与预览端点已注册；`GET /api/data/operators` 提供只读干员目录，`/game-assets/{kind}/{file}` 提供同源头像/图标（`LA_PLUMA_GAME_ASSET_DIR` 覆盖或 MAA 资源 template）；`/api/config/ui` 的 `operatorId` 默认 `char_002_amiya` 并校验目录存在，`signature` 空白时回退默认台词“今天也请多指教”；完整前端构建产物内嵌到 `internal/httpapi/web/dist`（`scripts/prepare-web-dist.mjs` 同步），由 `webui.go` 提供 SPA、CSP 与缓存头。维护/通知/训练/作业/配置/计划端点全部按 Huma 契约注册；未实现端点返回 `404` problem+json，不保留旧 `/api/agent` 兼容。
- G6 发布硬化：`cmd/server/main.go` 支持 `core`/`resource` 安装与 `core verify` 子命令和 `--recover` 恢复模式；维护更新在进程内重载 Core/资源，不使用退出码 75；启动状态 `startup-state.json` 连续 3 次失败进入恢复模式。Docker 镜像只含 Go 二进制与前端产物（Debian slim + adb/git），entrypoint 保留 root 修属主后 setpriv 降权；部署/迁移文档见 `docs/guides/deployment.md` 与 `docs/guides/migration.md`。

## 验证

以下命令在仓库根目录执行（`archcheck` 也接受在 `apps/server` 下运行）：

| 目的 | 命令 |
| --- | --- |
| Go 构建 | `CGO_ENABLED=0 go build ./apps/server/...` |
| Go 静态检查 | `CGO_ENABLED=0 go vet ./apps/server/...` |
| Go 静态分析 | `golangci-lint run ./apps/server/... ./packages/maa-go/...` |
| 分层/护栏 | `go run ./apps/server/cmd/archcheck` |
| 格式检查 | `gofmt -l apps/server` |

仓库不维护自动化回归测试；行为与真机结论只能来自一次性验证与真实链路观察，脚本不入库。
