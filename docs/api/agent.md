# Agent API 使用指南

La Pluma Next 提供面向 Agent 的 manifest/status/actions 控制接口。Manifest 与 OpenAPI 由同一份能力清单生成，公开每个动作的风险、dry-run、轮询与停止方式。

## 发现能力

```bash
curl http://localhost:3000/api/agent/manifest
curl http://localhost:3000/api/agent/openapi.json
```

## 读取状态

```bash
curl http://localhost:3000/api/agent/status
```

返回 MAA 版本、任务状态、ADB 连接、前台窗口、WebRTC 预览可用性、最近日志与下一步建议。连接相关接口的 `profileId` 是执行配置 UUID，省略时使用 `activeProfileId`；显式传入非 UUID（含旧连接名 `default`）返回 400 `AGENT_VALIDATION_PROFILE_ID_INVALID`，已不存在的 UUID 返回 404。显式传入的 `adbPath`、`address` 或 `clientType` 覆盖配置中的同名字段。

## 运行环境诊断

```bash
curl 'http://localhost:3000/api/agent/diagnostics'
curl 'http://localhost:3000/api/agent/diagnostics?command=roguelike'
```

`GET /api/agent/diagnostics` 返回只读诊断报告：

| 检查 | `id` | 内容 |
| --- | --- | --- |
| 运行环境 | `runtime` | maa-cli 与 MaaCore 版本是否可读 |
| 设备连接 | `connection` | ADB 设备是否可连接，附地址、设备摘要与前台包名 |
| 资源状态 | `resource` | 资源版本新鲜度与关键目录条目（`version.json`、`tasks`、`template`） |
| 任务预检 | `execution` | 可选 `command` 的参数预检、当前任务与执行租约 |

每个检查含 `status`（`pass`/`warn`/`fail`，类型保留 `unknown`）、`summary`、`details`、可选 `hint` 与 `locations`；整体 `status` 为 `fail` 优先的 `error`/`warn`/`ok`，`ok` 仅在全部通过时为 true，`conclusion` 给出摘要。除探测 ADB 外不产生副作用，不创建 Run。四项探测进程内合并并短时缓存（约 1.5 秒），并发请求只启动一次；响应固定 `Cache-Control: no-store`。未配置 token 时按来源限流（默认每分钟 30 次，429 `AGENT_RATE_LIMITED` + `Retry-After`）；配置 token 后由鉴权承担边界。

## 推荐执行流程

```bash
# 检查模拟器连接（profileId 取 GET /api/agent/execution-profiles 的 profiles[].id）
curl -X POST http://localhost:3000/api/agent/actions/test-connection \
  -H 'Content-Type: application/json' -d '{"profileId":"6f1c2a9e-3b7d-4c1e-9a52-1d8e7f3b6c40"}'

# WebRTC 实时预览
curl -X POST http://localhost:3000/api/agent/webrtc/start \
  -H 'Content-Type: application/json' -d '{"profileId":"6f1c2a9e-3b7d-4c1e-9a52-1d8e7f3b6c40","deviceId":"mumu-la-pluma"}'

# 启动游戏
curl -X POST http://localhost:3000/api/agent/actions/start-game \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: start-game-20260712-01' \
  -d '{"profileId":"6f1c2a9e-3b7d-4c1e-9a52-1d8e7f3b6c40","waitForCompletion":true}'

# 先检查理智作战计划，不触发 MAA
curl -X POST http://localhost:3000/api/agent/actions/fight \
  -H 'Content-Type: application/json' \
  -d '{"stages":[{"stage":"1-7","times":3}],"medicine":0,"stone":0,"dryRun":true}'

# 检查并开始今日流程
curl -X POST http://localhost:3000/api/agent/actions/run-daily-flow \
  -H 'Content-Type: application/json' -d '{"dryRun":true}'
curl -X POST http://localhost:3000/api/agent/actions/run-daily-flow \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: daily-flow-20260712-01' \
  -d '{"dryRun":false}'

# 立即拿到 runId，稍后查询终态（取得执行权后返回 202）
curl -X POST http://localhost:3000/api/agent/actions/run-daily-flow \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: daily-flow-20260712-02' \
  -d '{"dryRun":false,"waitForCompletion":false}'

# 轮询运行快照与按 runId 查询
curl 'http://localhost:3000/api/agent/runs/current?lines=80'
curl 'http://localhost:3000/api/agent/runs/00000000-0000-4000-8000-000000000000'

# 只终止指定 run
curl -X POST http://localhost:3000/api/agent/actions/stop \
  -H 'Content-Type: application/json' \
  -d '{"runId":"00000000-0000-4000-8000-000000000000"}'
```

## Web UI 专用入口

以下端点由 Web UI 使用，未在 `AGENT_OPERATIONS` 中注册，也不出现在 manifest/OpenAPI；Agent 应使用 manifest 动作。

```bash
# 日常流程手动触发；默认同步，支持 waitForCompletion=false
curl -X POST http://localhost:3000/api/agent/schedules/manual/execute \
  -H 'Content-Type: application/json' -d '{"taskFlow":[...]}'

# 作业集 continuous/manual
curl -X POST http://localhost:3000/api/agent/copilot-sets/12345/execute \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: copilot-set-20260712-01' \
  -d '{"mode":"continuous","raid":"normal","selectedIndexes":[0,1]}'
curl -X POST http://localhost:3000/api/agent/copilot-sets/12345/execute \
  -H 'Content-Type: application/json' \
  -d '{"mode":"manual","selectedIndexes":[0,1]}'

# 继续 manual 作业集（run 必须处于 waiting）
curl -X POST http://localhost:3000/api/agent/actions/continue-copilot-set \
  -H 'Content-Type: application/json' \
  -d '{"runId":"00000000-0000-4000-8000-000000000000"}'
```

### 作业队列执行

「作业队列」按显式条目提交 `run_copilot_queue`，不经过作业集计划，也不写 `copilot-progress.json`。条目 1–50 项，`clientId` 在本次请求内唯一（`[A-Za-z0-9][A-Za-z0-9._:-]{0,127}`）；`source=prts` 用正整数 `copilotId`，`source=file` 用受管 `copilot-imports/` 内的绝对 `.json` 路径。`mode` 为 `continuous`（默认，旧 `app`/`cli` 同义）或 `manual`；每项 `mode` 可用 `normal`（默认）、`raid`、`both` 或 `auto`；预设编队只展开普通模式。`failurePolicy` 为 `stop`（默认）或 `continue`；`queueId` 可选（缺省 `copilot-queue`，仅字母数字与 `.`/`_`/`-`，1–64 位），`name` 可选（缺省“作业队列”，最多 128 字）；`options` 与作业集执行同组字段；`waitForCompletion` 默认 true，Web UI 传 false 以先取 `runId`。

```bash
curl -X POST http://localhost:3000/api/agent/copilot-queues/execute \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: copilot-queue-20260712-01' \
  -d '{"queueId":"my-queue","name":"我的作业队列","mode":"manual","failurePolicy":"stop","entries":[{"clientId":"queue-a","source":"prts","copilotId":1088231,"mode":"normal"},{"clientId":"queue-b","source":"file","filename":"/path/to/copilot-imports/uuid.json","mode":"raid"}],"waitForCompletion":false}'

curl -X POST http://localhost:3000/api/agent/actions/continue-copilot-queue \
  -H 'Content-Type: application/json' -d '{"runId":"…"}'
curl -X POST http://localhost:3000/api/agent/actions/skip-copilot-queue-entry \
  -H 'Content-Type: application/json' -d '{"runId":"…"}'
```

- 同步终态响应与作业集同形：`runId`、`run`、`state`、`mode`、`queueId`、`name`、`failurePolicy`、`summary`、`message`；`waitForCompletion=false` 在取得执行权或进入 waiting 后返回 202，`data.accepted=true`。
- manual 首项完成后 Run 为 `waiting`，响应带 `waitingForNext:true`、`nextEntry` 与当前 `summary.taskResults`；继续与跳过只在该状态可用。跳过把下一个 `pending` 改为 `skipped` 并保持 waiting；已无 pending 时结算 `succeeded`。
- 错误码：`AGENT_RUN_NOT_FOUND`（404）、`AGENT_COPILOT_QUEUE_NOT_WAITING`（409）、`AGENT_COPILOT_QUEUE_SESSION_LOST`（409）、`MAA_EXECUTION_BUSY`（409，保持 waiting 且不消耗条目）、`AGENT_VALIDATION_*`（400）、`AGENT_COPILOT_QUEUE_UNAVAILABLE`（502）。
- 停止用 `POST /api/agent/actions/stop?runId=`：waiting 直接 `stopped` 并保留逐项结果；running 转 `stopping`，执行器在下一项前退出；accepted 直接取消。逐项状态、`failurePolicy`、waiting 与重启语义见[执行身份与生命周期](../architecture/execution.md#43-显式作业队列)。

### 自定义基建排班文件

Web UI 的排班编辑器通过下列端点读写 MAA 配置目录 `infrast/` 下的 JSON。这些入口不创建 Run、不占租约、不做任务参数预检。

```bash
# 列出：{directory, schedules}，每项含 name/title/planCount/updatedAt/valid
curl 'http://localhost:3000/api/agent/infrast-schedules'

# 读取：{name, document}，name 与 maa-cli 解析 filename 的规则一致
curl 'http://localhost:3000/api/agent/infrast-schedules/document?name=daily.json'

# 保存：{name, document}，按 Core 协议校验后原子写入
curl -X PUT http://localhost:3000/api/agent/infrast-schedules/document \
  -H 'Content-Type: application/json' \
  -d '{"name":"daily.json","document":{"plans":[{"rooms":{}}]}}'
```

`name` 相对 `infrast/`，也可传入落在该目录内的绝对路径；`..`、非 `.json` 与符号链接逃逸拒绝。读取返回原始 JSON、不补默认值；保存只校验已知字段，未知扩展字段原样保留。文件位置、校验与协议见[日常流程与定时触发](../specs/domain/scheduling.md#自定义基建排班)。错误码：`AGENT_INFRASTRUCT_SCHEDULE_INVALID`（400）、`AGENT_INFRASTRUCT_SCHEDULE_NOT_FOUND`（404）、`AGENT_INFRASTRUCT_SCHEDULE_IO_FAILED`（500，`retryable:true`）。Agent 执行基建换班应使用 `run-task` 的 `Infrast` 任务配置。

### 维护更新端点

Core/CLI/资源更新创建服务端 Run；CLI 或自定义调用方可用同一套 API。

```bash
# 取得执行权、产生维护子进程前返回 202 与 runId
curl -X POST http://localhost:3000/api/agent/actions/update-core \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: update-core-20260712-01' \
  -d '{"waitForCompletion":false}'

# 轮询终态与进度
curl 'http://localhost:3000/api/agent/runs/00000000-0000-4000-8000-000000000000'

# 按 runId 停止：终止受管维护子进程，终态 stopped
curl -X POST http://localhost:3000/api/agent/actions/stop \
  -H 'Content-Type: application/json' -d '{"runId":"…"}'
```

`update-cli`（body 可选 `channel`）与 `hot-update-resources` 共用响应形状：默认同步返回既有领域字段并新增 `runId`、`run`、`pollUrl`、`stopUrl`；`waitForCompletion=false` 在取得执行权后返回 202。失败保留 `AGENT_MAA_UPDATE_CORE_FAILED`、`AGENT_MAA_UPDATE_CLI_FAILED`、`AGENT_MAA_RESOURCE_UPDATE_FAILED`，并把同一错误模型写入 `run.error`。三类更新与自动化、日常流程共用租约，占用返回 409；`dryRun` 只返回计划、不创建 Run。

`update-core` 的 `steps.core.success`/`steps.resources.success` 由实测状态派生，并携带 `channelPersisted`：核心安装/更新及内置资源同步成功、但渠道未写入 `cli.toml` 时仍 200，`channelPersisted===false` 且 message 明确“渠道配置未能持久化”。core 成功后的失败按步骤归因：资源状态无法确认返回 `AGENT_MAA_UPDATE_RESOURCE_FAILED`（`failedStep:'resources'`、`coreUpdated:true`，实测 `runtime` 一并返回），版本刷新失败返回 `AGENT_MAA_UPDATE_CORE_FAILED`（`failedStep:'runtime'`、`coreUpdated:true`）；只有 core 本身失败才写 `failedStep:'core'` 与 `coreUpdated:false`。客户端据此在 core 已更新但资源未确认时提供资源重试。

资源热更新 same-time single-flight 但不排队：已有 `hot-update-resources` 进行中时，后到请求先创建本次 Run，再立即以 409 `AGENT_MAA_RESOURCE_UPDATE_IN_PROGRESS`（`retryable:true`）失败；`details.activeRunId`/`activeRunState` 指向进行中的 Run，`details.runId`/`run` 是本次被拒并写 `failed` 的 Run。首个更新结束后可用同一请求重新发起。

更新渠道与资源源配置只读写 `cli.toml`：

```bash
curl 'http://localhost:3000/api/agent/update-channels'
curl -X POST http://localhost:3000/api/agent/actions/update-channel \
  -H 'Content-Type: application/json' -d '{"scope":"core","channel":"beta"}'
curl 'http://localhost:3000/api/agent/config/resource-source'
curl -X POST http://localhost:3000/api/agent/config/resource-source \
  -H 'Content-Type: application/json' \
  -d '{"autoUpdate":false,"warnOnUpdateFailure":true,"source":"git","git":{"backend":"git"},"mirrorchyan":{"checkInterval":600}}'
```

`GET /api/agent/update-channels` 返回 `{core, cli}`；`POST /api/agent/actions/update-channel` 成功后同形。`cli.toml` 缺失时返回缺省值，损坏或不可读时带 `degraded:true` 并记录错误。`GET /version` 的 `updateChannels` 同形，其 `resource` 在部分候选目录失败但仍有可用信息时也带 `degraded:true`；全部候选不可读时资源版本回退 `unknown`。

`GET/POST /api/agent/config/resource-source` 读写 `[resource]`。响应的 `git.url` 固定为 `https://github.com/MaaAssistantArknights/MaaResource.git`；请求的 `git` 只接受必填 `backend` 与可选 `branch`。省略 `git.branch` 保留已有分支，提交 `null` 或空白清除。提交 `url`、`useSshAgent`、`sshKey` 或 `passphrase` 返回 400 `AGENT_RESOURCE_SOURCE_INVALID`，`details.field` 指向字段，响应省略传入值。MirrorChyan 的 `cdkKind` 只回显形态（`none`/`plain`/`env`/`command`/`prompt`）；省略或留空 `cdk` 保留已保存凭据，`clearCdk:true` 清除。执行租约被占用时保存返回 409 `MAA_EXECUTION_BUSY`。这四个配置端点的契约以本节为准。

更新相关参数错误码：`AGENT_MAA_UPDATE_CORE_CHANNEL_INVALID`（400，`details.version`，仅显式传入且非 `stable`/`beta`/`alpha`）来自 `update-core`；`AGENT_MAA_UPDATE_CLI_CHANNEL_INVALID`（400，`details.channel`）与 `AGENT_MAA_UPDATE_CLI_UNSUPPORTED`（409，`retryable:false`，`details.channel`/`source`；`dryRun` 不拦截）来自 `update-cli`；`AGENT_UPDATE_CHANNEL_SCOPE_INVALID`（400）、`AGENT_UPDATE_CHANNEL_INVALID`（400）与 `AGENT_RESOURCE_SOURCE_INVALID`（400，`retryable:false`）来自渠道与资源源写入。

## 执行配置（多 profile）

执行配置文档由服务端独占维护，默认文件 `data/user-configs/execution-profiles.json`（`version: 2`）。`profile.id` 与 `plan.id` 都是服务端生成的 UUID v4，创建后不可变；`profile.name` 忽略大小写全库唯一。文档顶层 `revision` 每次写入递增，写操作请求体必须携带 `expectedRevision`，不一致返回 409 `AGENT_EXECUTION_PROFILES_REVISION_CONFLICT`。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/agent/execution-profiles` | 返回完整文档 `{version,revision,activeProfileId,profiles,plans}` |
| `PUT` | `/api/agent/execution-profiles` | `{expectedRevision,document}`；返回 `{document,planRegistration}`，文档保存与计划定时注册分别报告 |
| `POST` | `/api/agent/execution-profiles/active` | `{expectedRevision,profileId}`；只改 `activeProfileId` |
| `POST` | `/api/agent/execution-profiles/profiles` | `{expectedRevision,name,taskFlow?}`；创建 UUID 配置并复制 `default.toml` 的 connection/instance_options |
| `DELETE` | `/api/agent/execution-profiles/profiles/{profileId}` | `{expectedRevision,deleteData?,confirmDeleteData?}`；默认保留 TOML 与数据 |
| `GET` | `/api/agent/execution-profiles/import-candidates` | 列出非 UUID 的既有 maa profile |
| `POST` | `/api/agent/execution-profiles/import` | `{expectedRevision,profileName,name?}`；显式导入一个既有 profile |
| `POST` | `/api/agent/execution-profiles/plans/{planId}/execute` | 以 `run_daily_chain` 执行：单 Run、单租约、按 `profileIds` 串行；终态由 Run 决定 |

删除数据必须同时传 `deleteData:true` 与 `confirmDeleteData:true`，否则 400 `AGENT_EXECUTION_PROFILE_DELETE_CONFIRM_REQUIRED`；UUID 不复用。计划必须引用存在的配置，因此删除配置会连带删除引用它的计划：响应的 `removedPlans` 列出这些计划，调用方应显式提示用户。配置文档 JSON 损坏时返回 500 `AGENT_EXECUTION_PROFILES_DOCUMENT_CORRUPT`，原文件改名为 `*.corrupt-<timestamp>` 保留，不会被空文档覆盖。计划 `id` 即 `scheduleId`；`schedule.enabled` 的计划由服务端注册 cron，注册失败只在 `planRegistration` 中报告，不回滚已保存文档。

计划定时注册时快照 `profileIds`、各配置 `taskFlow` 与连接身份，之后修改文档不影响已触发的执行。手动执行响应为 `{runId,planId,success,stopped,message,summary}`，其中 `summary.profiles[]` 为每个配置的 `{profileId,profileName,status,message,summary}`，`summary` 是完整 `FlowExecutionSummary`；失败终态同样在 `result.summary` 保留该摘要，`error.details.planId` 指向计划。`failurePolicy=continue` 继续下一配置，`stop` 不启动剩余配置；用户停止后剩余配置保持 `pending` 且绝不启动，Run 终态 `stopped`。配置之间的客户端切换由各配置自己的 `taskFlow`（如 `closedown`/`startup` 任务）负责，链不注入额外步骤。运行中 `GET /api/agent/schedules/execution` 与 Run `progress` 增加 `planId`、`currentProfileIndex`、`totalProfiles`、`profiles[]`，顶层 `currentStep`/`currentTask`/`taskResults` 仍指向当前配置。每个成功完成的配置各发一条带配置名的通知，失败配置由链汇总与 Run 错误体现；链结束后统一执行养成回写。

账户级数据接口（`/data/depot`、`/data/operbox`、`/drops/*`、`/training/*`）与识别动作（`/actions/depot-recognition`、`/actions/operbox-recognition`）接受可选 `profileId`（query 或 body），缺省使用 `activeProfileId`；识别、读取与解析使用同一 `profileId`。训练队列写入、设置、计划生成/应用与任务流程同步同样按 `profileId` 读写，计划应用的 `queueRevision` 校验只针对该配置的队列。`/activity`、`/copilot-sets/{id}/plan`、作业集/队列执行与通用任务、肉鸽执行接受可选 `profileId`；作业进度按配置写入 `data/profiles/<uuid>/copilot-progress.json` 与 `activity-copilot-progress.json`，没有 `profileId` 时使用 `activeProfileId`，执行开始后进度与日志绑定提交时的配置。账户数据位于 `data/profiles/<uuid>/`，游戏级数据仍为全局。旧 `automation-tasks.json`、`profiles/default.toml` 与旧账户数据在首次读取配置时迁移，旧文件保留、目标存在不覆盖、文档最后写入，可重复重试。

## 响应、错误与 Run

Run DTO 在元数据记录了执行配置时返回 `profileId`（UUID）；链式执行的 `profileId` 属于发起请求的配置，逐配置进度仍以 `progress.profiles[]` 为准，旧记录缺省该字段。

所有标准响应含 `success`、`message`、`meta`；真实执行响应还含 `runId`、`run`、`pollUrl`、`stopUrl`，后台接受返回 202。`dryRun` 设 `meta.dryRun:true`；失败响应 `error` 含 `code`、`details`、`retryable`；执行器忙碌返回 409。`/api` 未匹配路径 404 `AGENT_ROUTE_NOT_FOUND`；JSON 解析失败 400 `AGENT_REQUEST_BODY_INVALID`，超限 413 `AGENT_REQUEST_BODY_TOO_LARGE`，字符集不支持 415 `AGENT_REQUEST_CHARSET_UNSUPPORTED`；路径参数解码失败 400 `AGENT_REQUEST_PATH_INVALID`；用户配置写接口（`POST /api/agent/config/user/{configType}` 与 `POST /api/agent/notifications/config`）请求体必须是 JSON 对象，否则 400 `AGENT_CONFIG_DATA_INVALID`。错误状态限制 400–599；业务错误保留公开 `code`/`message`/`details`/`retryable`，`retryable` 只来自错误本身；未知内部错误 500 `AGENT_INTERNAL_ERROR`，不泄露 message、details 或堆栈。错误响应与日志不回显查询串。

请求头 `x-request-id` 可选，合法值为 1–64 位字母、数字与 `.`、`_`、`:`、`-`，首字符必须是字母或数字；合法值原样出现在响应头、`meta.requestId` 与同一请求的 API 错误日志，非法值被替换为新 id 且不回显。执行日志在纳入 Run 时记录 `runId`/`operationId`，未纳入 Run 的直接调用不冒用其他执行；HTTP 请求结束不代表执行完成。4xx 记 WARN、未知 5xx 记 ERROR；日志不输出 Authorization、cookie、token、信令 ticket、密码与签名等凭据。

`runs/current` 返回 `run`、`activeRuns`、`lastRun` 与 `occupancy`，旧字段 `isRunning`、`taskName`、`schedule`、`recentLogs` 保留；`schedule.runId` 为 `null` 表示该流程没有 Run 身份。活动的 `run_daily_chain` 在 `run.progress` 带 `planId`、`currentProfileIndex`、`totalProfiles`、`profiles[]`，`currentStep`/`currentTask`/`taskResults` 指向当前配置。活动的肉鸽/生息演算 `run_task` 在 `run.progress.roguelike` 暴露实时进度；观察到 `BlackFlow*` 时带 `blackflow` 子投影；`stopping` 期间仍可读取；终态快照在 `result.summary.progress`，失败在 `error.details.summary.progress`，`lastRun` 不追加 `progress`。字段、占用与租约投影、进度语义见[执行身份与生命周期](../architecture/execution.md#21-运行快照)。

目标停止按 `runId` 保护：未开始的 run 直接取消且不发设备命令，`running` 的 run 转 `stopping` 并只向该 run 自己登记的受管子进程发送停止，旧终态返回 `alreadyTerminal`，重复停止保持成功。设备按 `deviceKey` 并发后不同 run 各自停止，不再有“只有当前执行可停”的 409。`mode` 可取 `now`（缺省）或 `after-combat`；后者只对正在战斗的肉鸽/生息演算 run 延后受理，响应保留 `run.state=running`、返回 `pendingStop` 并在进度中给出同一 `stopIntent`，设备停止在战斗结束或 600 秒上限后下发，其余情况退化为立即停止；重复请求返回同一 `pendingStop` 与 `alreadyPending:true`。`stopRequested` 表示停止意图已记录，`deviceStopRequested` 表示是否真的发出设备停止。完整停止矩阵见[执行身份与生命周期](../architecture/execution.md#4-取消语义)。

`Idempotency-Key` 是可选请求头，适用于启动游戏、理智作战、通用任务、今日流程、作业集、显式队列与 `/schedules/{scheduleId}/execute`。相同 key、相同输入重试返回原 `runId`，对象键顺序不影响比较，显式参数差异视为不同输入。幂等键按 `operationId` 分区；重放、键释放、持久化、重启 `interrupted` 与终态保留见[执行身份与生命周期](../architecture/execution.md#32-幂等与重试)。

Run 存储以单个服务实例为边界；路径用 `LA_PLUMA_AGENT_RUN_STORE`，默认位置与单实例约束见[服务端运行时与持久化](../architecture/backend-runtime.md#run-存储与幂等记录)。

## 通用任务

优先使用 `fight`、`run-daily-flow` 等语义化动作。只有明确知道 MAA CLI 参数时才用通用白名单入口：

```bash
# 白名单 maa-cli 子命令
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' \
  -d '{"command":"reclamation","args":["Tales","-m","1"],"taskName":"生息演算","waitForCompletion":true}'

# 动态任务配置
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' \
  -d '{"command":"run","args":["agent-award"],"taskConfig":{"name":"领取奖励","type":"Award","params":{"award":true}},"waitForCompletion":true}'
```

`command` 只接受 maa-cli 子命令；`Award`、`Depot`、`OperBox`、`Infrast`、`Recruit`、`Mall` 等 Core 任务类型没有对应 CLI 子命令，必须用 `command:"run"` 与 `taskConfig` 走动态任务，`args` 首项用作临时任务文件名前缀。

理智作战按关卡逐条执行：`stages` 每项生成一次 `maa-cli fight <stage> [--times <n>]`，共享 `medicine`/`medicineExpireDays`/`stone`/`series`。`medicineExpireDays` 用 `--medicine-expire-days` 按过期天数选临期药；旧调用方可传 `expiringMedicine`（按瓶数），映射到 `--expiring-medicine`。`series` 范围 -1~10，旧资源只接受 -1~6。越界或非整数返回 400 `AGENT_VALIDATION_FIGHT_OPTIONS_INVALID`；多关不拼成逗号参数，含逗号的旧式关卡串仍拆成逐关。整个 Run 由逐关结果统一结算，任一关真实失败或收到停止都阻止后续关卡；`waitForCompletion=false` 在首关取得执行权后返回 202；按目标停止终止当前关，最终 `stopped`。同步响应的 `result.stages` 逐关给出 `status`（`success`/`skipped`/`stopped`/`pending`）、`message` 与输出，`result.stopped` 表示是否因停止结束。关卡未开放记 `skipped` 并继续，理智耗尽记 `skipped` 并跳过剩余；活动代号映射与开放预检属于日常流程，本入口按请求代号原样下发。`dryRun` 的 `plan.stages` 列出每关完整参数，`plan.args` 保留首关参数以兼容旧读取方。

认证：设置 `LA_PLUMA_TOKEN` 后，Agent API、其他 `/api/*` 与信令票据入口都需要 `Authorization: Bearer <token>` 或 `X-La-Pluma-Token`；未设置时认证关闭。认证失败 401 `AGENT_AUTH_REQUIRED`，失败限流 429 `AGENT_RATE_LIMITED`，未设置令牌时信令票据入口拒绝跨源并返回 403 `AGENT_SIGNALING_ORIGIN_FORBIDDEN`。令牌比较、按来源限流与信令来源规则见[部署指南](../guides/deployment.md#跨域与访问来源)；信令凭据迁移见[部署指南](../guides/deployment.md#信令凭据与上游端口边界)。

### 游戏内培养与游戏主题

`OperProgress` 与 `SwitchTheme` 使用 maa-cli 0.7.8+ 的动态任务通路，Agent 通过 `run_task` 提交，不使用专用 CLI 子命令。

```bash
# 游戏内培养，会消耗材料与龙门币
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: operator-progress-01' \
  -d '{"command":"run","taskConfig":{"name":"游戏内培养","type":"OperProgress","params":{"plans":[{"role":"Warrior","name":"银灰","elite":2,"skill_level":7,"skill_mastery":[0,0,1]}]}},"waitForCompletion":false}'

# 多个候选主题由 Core 随机选一个
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: switch-game-theme-01' \
  -d '{"command":"run","taskConfig":{"name":"游戏界面主题更换","type":"SwitchTheme","params":{"themes":["夜间","银凇"]}},"waitForCompletion":false}'
```

培养计划每项用游戏内干员名 `name`；`role` 可省略或 `Unknown` 由 Core 推断，也可指定 `Pioneer`、`Warrior`、`Tank`、`Sniper`、`Caster`、`Medic`、`Support`、`Special`。目标为 `elite`（1–2）、`skill_level`（2–7）与 `skill_mastery`（三个 0–3 整数，依次对应三个技能，0 表示不处理）；未配置的目标不执行。`plans` 不能为空，每项至少选择一个目标，否则执行前拒绝。培养可能自动合成材料，缺双芯片时可能消耗采购凭证购买芯片助剂；专精结果中的“已启动训练”不代表完成或目标达成。

Core 每轮最多启动一项专精训练。本次已启动，或训练室本轮开始前已被占用时，同一计划剩余专精槽位与后续计划的专精目标本轮都不执行；已发出的训练结果保留在 `details`，没有回调的剩余目标以 `deferredMastery` 与 `deferredCount` 标出，需后续再次提交。两类任务沿用 Run 身份、幂等、轮询与目标停止；结果动作的 `action` 为 `operprogress`/`switchtheme`，保留 `success`/`failed`/`skipped`。独立任务明细在 `run.result.actions`；确认失败返回 `AGENT_GAME_TASK_FAILED`（422，`retryable:false`），Run 为 `failed`，明细在 `run.error.details.actions`。`Completed` 在精英化与技能等级条目中表示目标达成，在专精条目中只表示训练已启动。`switchtheme` 不产生逐条明细。部分培养失败不会仅因 CLI 正常退出而报成功；缺完整有效回调时 `observed:false`，只确认进程结束。事件粒度取决于实际 Core 与资源组合，不能仅凭静态契约确认设备侧可用。

### 动态多任务与 variants

`taskConfig` 支持旧的单任务对象；需要按数组执行时改为 `{tasks:[...]}`，每项同形，并可使用上游 `strategy` 与 `variants`：

```bash
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' -H 'Idempotency-Key: dynamic-tasks-01' \
  -d '{"command":"run","args":["daily"],"taskConfig":{"tasks":[
    {"name":"领取奖励","type":"Award","params":{"award":true}},
    {"name":"基建换班","type":"Infrast","params":{"mode":10000},"strategy":"merge","variants":[
      {"condition":{"type":"Time","start":"18:00:00","end":"04:00:00"},"params":{"plan_index":0}},
      {"condition":{"type":"Weekday","weekdays":["Mon","Thu"]},"params":{"plan_index":1}},
      {"params":{"plan_index":2}}
    ]}
  ]},"waitForCompletion":true}'
```

- `tasks` 为非空数组，顺序即执行顺序；每项必须提供 `name` 与 `type`，`params` 可省略；`strategy` 为 `first`（默认）或 `merge`，`variants` 为上游变体数组。
- `condition` 只能写在 `variants[i].condition`；任务对象或 `tasks` 顶层出现 `condition`、未知字段或非法 `strategy` 都在创建 Run 前返回 400。条件由 maa-cli 在每个任务开始时求值，本服务只校验结构并透传。
- 每个任务用独立临时任务文件执行，整个数组共享同一执行租约。结果按索引归档到 `run.result.tasks[i]`：`index`（0 基）、`name`、`type`、`status`（`success`/`failed`/`stopped`/`pending`）、`message`、`stdout`、`stderr`；游戏任务项另带 `actions`。顶层 `run.result.actions` 汇总所有游戏动作。
- 某任务失败后仍继续后续任务；全部结束后 Run 为 `failed`，错误码 `AGENT_DYNAMIC_TASKS_FAILED`，`error.details.taskIndexes` 给出失败索引，`error.details.tasks` 保留逐项结果。为限制体积，`error.details.tasks[i].stdout`/`stderr` 截断到 4096 字符并带 `stdoutTruncated`/`stderrTruncated:true`；完整输出保留在 `result.tasks[i]`。单任务失败沿用原有错误码与字段。
- 停止以 Run 为目标并幂等：执行中的任务收设备停止并记 `stopped`，后续任务不启动并保持 `pending`；重复停止沿用 Run 层保护。`waitForCompletion=false` 时任务链后台继续，202 只表示首个任务已启动。
- 变体条件全不匹配的任务不产生设备动作，maa-cli 正常退出时按成功结算。`variants`/`strategy` 只作用于动态任务通路。
- `StartUp`、`Fight`、`CloseDown` 可设置 `client_type`；maa-cli 会把 Run 顶层 `client_type`（任务 `params.client_type`，缺省取连接 profile）强制写回这三类任务。为避免静默覆盖，`params.client_type` 或 `variants[i].params.client_type` 与顶层不一致时在生成任务文件前返回 400 `AGENT_VALIDATION_TASK_CONFIG_INVALID`；只在 variant 写 `client_type` 而任务 `params` 未声明时同样 400，并要求统一写在任务 `params.client_type`。取值必须是 `Official`/`Bilibili`/`Txwy`/`YoStarEN`/`YoStarJP`/`YoStarKR`。

### 肉鸽与生息演算高级参数

CLI 参数只覆盖 maa-cli 0.7.8 支持的子集；MaaCore 新增主题、模式与参数用 `command=run` + `taskConfig` 动态任务：

```bash
# 黑流树海刷开局
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' \
  -d '{"command":"run","args":["roguelike"],"taskConfig":{"name":"集成战略","type":"Roguelike","params":{"theme":"BlackFlow","mode":30003,"blackflow_start_animals":["swaddled_cat"],"blackflow_start_rewards":3,"roles":"稳扎稳打","stop_when_investment_full":true}},"waitForCompletion":false}'

# 生息演算重启锚点 RA-1
curl -X POST http://localhost:3000/api/agent/actions/run-task \
  -H 'Content-Type: application/json' \
  -d '{"command":"run","args":["reclamation"],"taskConfig":{"name":"生息演算","type":"Reclamation","params":{"theme":"RelaunchAnchor","mode":16}},"waitForCompletion":false}'
```

- `Roguelike.params.theme` 为 `Phantom`、`Mizuki`、`Sami`、`Sarkaz`、`JieGarden` 或 `BlackFlow`；`mode` 必须属于主题：通用 `0`/`1`/`4`/`6`/`7`，萨米额外 `5`，萨卡兹额外 `10001`，界园额外 `20001`，黑流树海 `0`/`1`/`30001`/`30003`。
- `mode=20001` 必填 `find_playTime_target`（1 令、2 黍、3 年）；`mode=30003` 必填 `blackflow_start_animals`（0–2 项，羽蛇最多一项）与 `blackflow_start_rewards`（0–4095 位掩码），启用 `blackflow_start_utopia` 时还需非空且不重复的 `blackflow_start_reward_priority`。
- `Reclamation.params.theme` 为 `Tales` 或 `RelaunchAnchor`；沙洲遗闻模式 `0`/`1`，重启锚点 `16`/`32`/`48`。沙洲遗闻模式 1 必须显式提供非空 `tools_to_craft`：Core 的 `ReclamationCraftTaskPlugin` 直接读取该键，省略会让 Core 抛未捕获异常并中止 CLI；预检在创建 Run 前返回 `AGENT_VALIDATION_TASK_CONFIG_INVALID`。`increment_mode` 只能 0/1，`num_craft_batches` 必须正整数（缺省 Core 取 16），`clear_store` 为布尔。
- CLI 通路在创建 Run 前预检：主题、模式或加号点击方式超出 maa-cli 能力时返回 400 `AGENT_VALIDATION_TASK_ARGS_INVALID` 并提示改用动态任务；沙洲遗闻模式 1 缺 `--tools-to-craft` 同样返回该码，避免默认 16 批荧光棒静默接管。动态任务参数非法返回 `AGENT_VALIDATION_TASK_CONFIG_INVALID`。
- 肉鸽/生息演算在检查点建立后注册进度跟踪器：活动期从 `runs/current` 的 `run.progress.roguelike` 读实时 `mode`、局数、当前局、结算支持、当前动作、最近 5 局与最近事件；观察到 `BlackFlow*` 时带 `blackflow`，未观察到为 `null`。终态写入 `run.result.summary.progress`，失败写入 `run.error.details.summary.progress`，`summary.observed` 合并进度观察。目标局数优先取 `taskConfig.params.starts_count` 或 CLI `--starts-count`/`--start-count`，否则取 `StartExplore.max_times`；`2147483647`（无限）按未知处理。`settlementSupported=false` 表示该模式不提供结算数据，`null` 表示无法确定。

## 养成材料筹备队列与任务流程

`/training/*` 管理培养目标的材料筹备与刷关计划，不在游戏内执行精英化、技能升级或专精；游戏内培养用 `OperProgress`。

添加目标与生成预览不会首次应用任务流程：

- **生成**：先 `POST /api/agent/training/plan`（`mode` 为 `current` 或 `all`）。计划响应的 `summary` 携带判定所用 `gameDate`、`clientType`、`todayOpenResourceStages` 与 `todayClosedResourceStages`；计划不落盘，服务端不保存版本，也没有持久化迁移。
- **应用**：把返回计划原样放入 `POST /api/agent/actions/apply-training-plan` 的 `plan`，必须保留 `queueRevision`、`openStages` 与 `summary`。先校验 `queueRevision`，队列已变化或缺少版本返回 409；再按当前 profile 的客户端类型、当前游戏日与实时关卡开放状态重算打算应用的关卡。游戏日不一致、客户端类型不一致或任一关卡当前关闭时返回 409 `AGENT_TRAINING_PLAN_STALE`，`error.details` 为 `{reason:'game_day'|'client_type'|'stage_closed', gameDate, planGameDate, clientType, planClientType, closedStages}`，客户端需重新预览。旧计划缺 `summary` 时按 `openStages`/`stages` 重算，全部仍开放则允许应用；`openStages` 存在（含空数组）即为权威。上下文校验失败发生在任何 automation 配置、队列或定时写入之前，不创建 Run，也不影响已有 Run/cron。
- **部分成功**：应用成功后服务端按更新后的 automation 配置重新注册已存在的默认定时任务；响应可选 `scheduleSync` 为 `{attempted, success, message, missingTimes?}`。`attempted:true, success:false` 表示配置与队列已应用但定时注册失败（含部分时间点失败），客户端应保留计划并给出重试入口。普通队列同步（`/training/sync` 或队列写入自动同步）不会创建或重注册定时任务。

养成端点共用本地资源错误映射：依赖本地 MAA 游戏资源（`item_table.json` 或 `item_index.json`）的操作在资源缺失或损坏时返回 503，错误码 `LOCAL_RESOURCE_MISSING` 或 `LOCAL_RESOURCE_INVALID`；message 提示先获取游戏资源或检查 MAA 资源目录，`error.details.resourcePath`（字段不符时另有 `details.field`）指出文件。可选材料快照、掉落数据等可降级数据缺失时继续使用已有快照或经验估算，不阻断计划生成。

`GET /api/agent/training/operators` 返回 `operators`、`count` 与 `recognition`。`recognition.status` 为 `complete`/`partial`/`missing`，`total`/`owned`/`unknown` 为目录、已拥有与未确认数量，`missing` 列出未确认拥有状态的干员 id，`recognizedAt` 为快照时间。候选行 `ownership` 为 `owned`/`unowned`/`unknown`；`unknown` 行以 `trainingStatus=unrecognized` 标记且不能加入队列。旧服务端无 `recognition` 时按未知处理，不得当完整识别。

`GET /api/agent/training/queue` 返回队列 `revision`、`flowSync` 与当前计划上下文 `gameDate`（`YYYY-MM-DD`）和 `clientType`。上下文由当前连接 profile 与游戏日历计算，不读活动表；`clientType` 已按服务区归一化。同步状态为 `not_applied`/`synced`/`failed`，并提供实际 `flowName`、`taskName`。显式应用后，添加、移除与排序按已应用计划范围同步智能养成关卡；清空队列移除智能关卡、保留普通关卡。

队列变更响应的 `queueUpdated:true` 表示已保存；即使请求成功仍须检查 `flowSync.status`，`failed` 表示任务流程未同步，可调用 `POST /api/agent/training/sync` 重试，无需重复增删。添加接口支持从零开始的 `position` 用于原位恢复；排序要求 `operatorIds` 包含全部队列项且不重复。
