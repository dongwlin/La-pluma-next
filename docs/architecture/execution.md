# 执行身份与生命周期

本文是 Run 身份、状态、取消、入口覆盖与前端执行控制器的唯一出处。权威实现位于 `apps/server/src/services/agentRunService.ts`、`runSnapshotService.ts`、`executionCoordinatorService.ts`、`copilotSetRunService.ts`、`maaProcessService.ts`、`roguelikeStopIntentService.ts`、`scheduleFlowExecution.ts` 与 `apps/web/src/features/task-execution/`。文档与代码冲突时以代码为准。

## 1. 执行身份

一次设备执行由服务端 Run 表示，不是 HTTP 请求、页面实例或 MAA 子进程。

| 字段 | 含义 | 约束 |
| --- | --- | --- |
| `runId` | 单次执行的稳定身份 | 服务端生成 UUID，创建后不变 |
| `operationId` | 动作类别，如 `run_task`、`run_daily_flow`、`run_daily_chain` | 幂等键按它分区 |
| `idempotencyKey` | 调用方提供的逻辑请求键，可空 | `[A-Za-z0-9][A-Za-z0-9._~:-]{0,127}` |
| `input` / 指纹 | 归一化请求输入 | 同键不同输入拒绝 |
| `state` | 生命周期状态 | 见第 3 节 |
| `acceptedAt` / `startedAt` / `finishedAt` | 接受、开始、结束时间 | 终态必须有 `finishedAt` |
| `result` / `error` | 终态结果或结构化失败 | `failed`/`interrupted` 必须有 `error` |
| `links.self` / `links.stop` | 按 id 查询与目标停止入口 | `stop` 为 `/api/agent/actions/stop?runId=…` |
| `recovery` | 重启恢复边界，仅 `interrupted` 存在 | 见 5.4 |
| `progress` | 活动 run 的进度投影 | 读取时计算，不持久化 |

Run 存储是**单实例**语义，不要让多个 Node.js 进程同时读写同一文件。位置、覆盖变量与终态保留期限见[服务端运行时与持久化](backend-runtime.md#run-存储与幂等记录)；记录淘汰后按 `runId` 查询返回 404，同键请求会创建新 run。同一执行可被多个客户端观察，但同一时刻只应有一个由执行租约保护的设备变更者；Run 记录本身不提供跨实例协调。

## 2. 唯一状态来源

| 观察对象 | 权威来源 | 只回答什么 | 不能据此推断 |
| --- | --- | --- | --- |
| 执行身份与状态 | Run 记录；`GET /api/agent/runs/current`、`GET /api/agent/runs/{runId}` | 本次执行处于 accepted/waiting/running/stopping/终态 | 设备是否空闲、页面是否可见 |
| 活动身份集合与设备占用 | `runs/current` 的 `run`、`activeRuns`、`lastRun`、`occupancy` | 当前活动 run、其余 accepted 意图、最近终态、设备由 run 还是未纳管执行占用 | 执行结果；也不能证明租约之外的直接设备使用 |
| 当前 MAA 子进程 | `GET /api/agent/tasks/status` | 是否有受管子进程在跑及其 `taskName`/`stopRequested` | 整个流程是否完成；步间等待时它可以是 idle |
| 流程步骤进度 | `GET /api/agent/schedules/execution` | `isRunning`、`currentStep`、`totalSteps`、`currentTask`、`taskResults` 与流程 `runId`；`run_daily_chain` 另带 `planId`、`currentProfileIndex`、`totalProfiles`、`profiles[]` | 看不到进度就推断未运行；`runId` 为空只表示该流程没有 Run 身份 |
| 执行租约 | `apps/server/data/maa-execution.lock`（全局）与 `maa-execution.<deviceKey>.lock`（按设备）；快照 `occupancy.lease` | 哪个协作进程占用对应设备的变更权 | 执行结果；租约释放不代表流程成功 |
| 连接健康 | 前端 runtime-status 健康探针 | 浏览器能否访问后端 | 执行是否活动、成功或完成 |
| 全局运行展示 | `useRunStatusProjection` 写入 `statusStore.runStatus` | 当前 Run 快照的 UI 投影 | 后台任务所有权或独立终态 |

规则：

1. **Run 是身份与终态的唯一来源。** 进程 idle、流程 `isRunning=false`、页面卸载或轮询失败都不能写成“完成”。
2. **进程 idle 不等于流程完成。** 定时/日常流程在步骤之间会释放子进程，流程仍在进行；只有 Run 终态或流程结果能确认完成。日常流程 Run 只有持有自己的 `schedule.runId` 时才投影步骤，`accepted` 或 `schedule.runId` 指向别的流程时显示等待。
3. **流程进度是投影。** `schedules/execution` 与 Run `progress` 来自同一流程状态；纳入 Run 的流程在 `scheduleExecutionStatus.runId` 带自己的身份，未纳入的调用（当前为 Telegram）为 `null`。
4. **租约只做互斥。** 它防止协作进程同时操作设备，不记录业务结果；锁文件可回收只说明原持有进程不存活。
5. **页面不维护第二份运行状态机。** 页面可缓存展示，但停止、完成、重连恢复必须以 Run 快照对账；`useRunStatusProjection` 是 `statusStore.runStatus` 的唯一写入者。

### 2.1 运行快照

`GET /api/agent/runs/current` 返回快照而非单个 run：

| 字段 | 含义 |
| --- | --- |
| `run` | 当前活动 run：`running`/`stopping` 的设备持有者优先并按开始时间取最新；无持有者时 `accepted` 优先于 `waiting` |
| `activeRuns` | 全部活动 run，同一顺序；长度大于 1 表示还有额外活动意图（不同设备的并发执行或额外 accepted/waiting），不能当作同一个执行。每个活动 run 的 `progress` 都按自己的 `runId` 读取受管子进程、流程与作业集投影。Run DTO 的 `profileId` 来自提交元数据，用于区分并发执行所属配置；链式执行只标记发起配置，逐配置进度仍读 `progress.profiles[]` |
| `lastRun` | 按 `finishedAt` 的最近终态，只用于展示，不是调用方身份 |
| `occupancy` | 设备占用投影：`state`、`runId`、`runState`、`sources`、`lease`、`task`、`schedule` |
| `isRunning`/`taskName`/`startTime`/`taskType`/`stopRequested`/`logs` | 旧客户端任务进程字段，原样保留 |
| `schedule`/`recentLogs` | 旧客户端流程与日志字段；`schedule.runId` 是该流程身份，未纳管调用为 `null` |

`occupancy.state` 只描述当前谁在变更设备：

| 值 | 含义 |
| --- | --- |
| `run` | 活动 run 为 `running`/`stopping`，设备归该 run |
| `external` | 检测到任务进程、流程或存活租约，但没有持有执行权的 run |
| `pending` | 只有不持有执行权的活动意图：`accepted` run 或等待下一关的 `waiting` 作业集 |
| `idle` | 没有活动 run、任务、流程或存活租约 |
| `unknown` | 租约文件存在但无法解析，不能当作空闲 |

`sources` 列出证据组合（`run`、`task`、`schedule`、`lease`）。`lease.state` 为 `free`/`held`/`stale`/`unknown`；`stale` 表示锁文件仍在但记录的进程已不存活，可以回收。执行状态没有推送通道，客户端通过 HTTP 轮询；WebRTC 信令与任务执行状态无关。

## 3. 生命周期状态

```text
accepted ──start──> running ──stop accepted──> stopping ──exit──> stopped / failed
    │                  ├──settle─────────────> succeeded
    ├──stop accepted──> stopped（取消，从未执行）
    ├──pre-exec fail──> failed
running ──manual set waits for next entry──> waiting ──next──> running
waiting ──stop──> stopped
任意活动状态 + 服务重启 ──> interrupted（终态，不续跑）
```

| 状态 | 含义 | 设备租约 | 允许的下一状态 |
| --- | --- | --- | --- |
| `accepted` | 已落库接受，执行器尚未获得执行权 | 未持有 | `running`、`stopped`（取消）、`succeeded`、`failed` |
| `waiting` | manual 作业集/队列在两项之间等待确认，是活动状态 | 未持有 | `running`、`stopped`、`failed` |
| `running` | 执行器获得执行权（租约后、spawn 前也短暂处于此状态） | 持有 | `waiting`（仅 manual）、`stopping`、`succeeded`、`failed`、`stopped` |
| `stopping` | 停止请求已接受，等待子进程/流程退出 | 持有到退出 | `stopped`、`failed` |
| `succeeded` | 终态成功 | 已释放 | 无 |
| `failed` | 终态失败，`error` 必填 | 已释放 | 无 |
| `stopped` | 终态已停止；`result.canceled=true` 表示从未开始的取消 | 已释放 | 无 |
| `interrupted` | 服务重启或关闭截止时间内未确认结果（`error.code=AGENT_RUN_INTERRUPTED`） | 未知 | 无 |

约束：

- 终态不可变；重复写同一终态幂等，越级转换返回 `AGENT_RUN_STATE_CONFLICT`（409）。
- `accepted` 没有执行权：带 `runId` 的停止直接取消为 `stopped`，`result={canceled:true,reason:'stop_requested_before_start'}`，不发设备命令；取消可重复且保持 200。
- `waiting` 只用于 manual 作业集/队列：等待期间释放租约，其他客户端可合法占用；按 `runId` 停止直接转 `stopped`，保留逐项结果，未开始项保持 `pending`，不发设备命令。继续下一项会重新经过租约与 pre-start 门禁；租约被占用返回可重试的 409 `MAA_EXECUTION_BUSY`，保持 `waiting` 且不消耗条目。
- 执行器获得租约后、产生设备副作用前通过 `startAgentRunForExecution` 复核身份：只有 `accepted`/`waiting` 转 `running`，`stopping` 或终态返回 `AGENT_RUN_STOPPED_BEFORE_START` 并放弃启动；该错误不暴露给 HTTP 调用方，提交方最终看到自己的 run 为 `stopped`。
- `stopping` 不是终态，调用方必须继续查询到 `stopped`/`failed`/`interrupted`；重复停止返回同一状态。
- `interrupted` 只描述记录：重启或关闭超时后不自动续跑，也不证明设备空闲或旧进程已退出。`recovery.source` 区分 `server_restart` 与 `server_shutdown`。
- `discard` 仅用于执行前校验/占用拒绝，会删除记录并释放幂等键，不是公开状态。

### 3.1 响应与状态

| 场景 | HTTP | 响应要点 |
| --- | --- | --- |
| 同步执行完成 | 200 | `data.runId`、`data.run`、`pollUrl`、`stopUrl`；`run.state` 为终态 |
| 后台接受执行 | 202 | 同上，带 `Location` 与 `X-La-Pluma-Run-Id` |
| 幂等重放 | 200/202 | `Idempotency-Replayed: true`，返回原 `runId`；活动返回 202，成功/停止返回 200，失败/中断返回错误响应 |
| 执行前占用/校验失败 | 400/409 | `error.details.runId`/`run`；run 为 `failed`，幂等键释放，可用同键重试 |
| 执行中失败 | 4xx/5xx | `error.details.run` 为 `failed`，幂等键保留 |
| 已停止 | 200 | `data.run.state=stopped` |
| 战斗后停止已受理 | 200 | `stopRequested`、`deviceStopRequested=false`、`pendingStop`，run 仍 `running` |
| Run 持久化不可用 | 503 | `AGENT_RUN_PERSISTENCE_FAILED`（可重试）或 `AGENT_RUN_STORE_INVALID`（不可重试） |

`enrichAgentRun` 为活动 run 追加 `progress`：日常流程读取自己持有的 schedule 步骤；`run_daily_chain` 读取链投影的 `planId`、`currentProfileIndex`、`totalProfiles`、`profiles[]` 与当前配置的 `taskResults`；作业集读取服务端会话的 `setId`、`mode`、`phase`、`currentStep`/`totalSteps`、`nextEntry` 与逐项结果；显式队列读取队列投影；更新类 run 读取受管更新子进程；肉鸽/生息演算额外带结构化进度与 `stopIntent`。终态不追加进度，最终快照并入 `result.summary.progress` 或 `error.details.summary.progress`。

### 3.2 幂等与重试

- `Idempotency-Key` 可选；同一 `operationId` + 同键 + 同输入重放原 run；同键不同输入返回 `AGENT_IDEMPOTENCY_KEY_REUSED`（409）。
- 幂等记录随 Run 持久化，正常重启后仍有效；重启把活动 run 变为 `interrupted`，同键重试只重放该中断结果，不重新执行；重试必须换新键。
- 执行中失败保留键，因此同键重试会重放失败；只有执行前拒绝（占用、校验、准入落库失败）会释放键。
- 键保证受终态保留限制；记录淘汰后同键请求创建新 run。
- 未提供键时每次都是新 run；Web UI 由执行控制器生成并复用逻辑提交的键。
- 准入前落库失败会阻止执行并把 run 置为 `failed`；启动时 Run 存储初始化失败则纳入 Run 的执行接口整体关闭（503）；运行期写入失败返回可重试 503。

## 4. 取消语义

停止是服务端操作，入口为 `POST /api/agent/actions/stop`；`runId` 可放请求体或查询参数（`links.stop` 用查询参数），请求体优先。`mode` 取 `now`（缺省）或 `after-combat`；其他值返回 400 `AGENT_VALIDATION_STOP_MODE_INVALID`，显式 `null` 同样非法。

`mode=after-combat` 只对同时满足以下条件的请求延后受理：目标是 `operationId=run_task` 的肉鸽/生息演算 run；run 为 `running` 且当前仍登记着该 run 的受管子进程；从本次 run `startedAt` 之后的 `asst.log` 判定正处于战斗。任一条不满足都退化为立即停止，响应与 `now` 相同，不产生 `pendingStop`。

延后受理时：

- 响应 200，`stopRequested=true`、`deviceStopRequested=false`、`pendingStop={mode,requestedAt,deadline,combat}`；`requestedAt`/`deadline` 为 ISO 8601 字符串，`deadline` 为受理时刻加 600 秒，`combat=null` 表示无法判定。
- run 保持 `running`，不发设备停止命令；`progress.stopIntent` 与 `pendingStop` 相同，`message` 为 `等待战斗结束后终止`。
- 重复请求返回同一 `pendingStop` 与 `alreadyPending=true`，不建立第二个 watcher。
- 战斗判定只采信本次 run 开始后的日志行：最后一个标记决定状态，`StageInfo` 表示战斗中，只有 `RoguelikeCombatEnd` 清除状态，`StageInfoError` 不改变判定；无事件、读取失败或 `startedAt` 缺失按无法判定处理并立即停止。
- 等待只存内存，通过日志增量轮询；`ok`/`truncated` 增量出现 `RoguelikeCombatEnd` 即结束等待，文本为空、不可读、轮转或无结束标记时继续，600 秒上限后按既有路径下发。
- 下发停止复用按 `runId` 的受管进程停止与 `requestAgentRunStop`；进入 `stopping` 后 `progress.stopIntent` 消失。
- `mode=now`、旧式无 `runId` 停止、run 进入终态、子进程退出或服务关闭都会释放等待；`mode=now` 先取消已有 pending。
- 战斗状态依赖 MaaCore 把结构化回调写入 `asst.log`；真实设备上该回调的可见性尚未验证，不可读时保守退化为立即停止。生息演算若没有同类回调，同样退化为立即停止。

不带 `runId` 的旧式停止仍有效：停止没有 Run 身份的受管进程（Telegram、自动更新）与当前 run 自己的子进程/流程，并在存在活动 run 时记录停止意图；不连带终止其它设备上按 Run 管理的执行。响应对照下方矩阵，额外保留 `task`、`scheduleStopped`、`stopRequested`。

带 `runId` 的目标停止：

| 目标 run 状态 | HTTP | 结果 | 设备命令 |
| --- | --- | --- | --- |
| `accepted`（是否 current 均可） | 200 | 立即取消为 `stopped`，`acceptedRunCanceled=true` | 否 |
| `waiting`（manual；是否 current 均可） | 200 | 立即转 `stopped`，`waitingRunStopped=true`，未开始项保持 `pending` | 否 |
| `running` 且当前仍登记该 run 的受管子进程 | 200 | 记录 `stopping` | 是，`deviceStopRequested` 反映结果 |
| `running`（其它设备/已被后续步骤取代，未登记子进程） | 200 | 记录 `stopping`，pre-start gate 或执行器自行退出 | 否 |
| `running`，`after-combat`，肉鸽/生息演算且正在战斗 | 200 | 只记录 `pendingStop`，run 保持 `running` | 否，战斗结束或 600 秒上限后补发 |
| `running`，`after-combat`，其它情况 | 200 | 退化为立即停止，记录 `stopping` | 是 |
| `stopping` | 200 `alreadyStopping` | 保持 `stopping`，重发该 run 的设备停止 | 是（仍有子进程时） |
| 终态 | 200 `alreadyTerminal` | 原样返回 | 否 |
| 未知或已淘汰 | 404 `AGENT_RUN_NOT_FOUND` | 无 | 否 |

规则：

- 旧 `runId` 不会误伤新运行：终态只返回 `alreadyTerminal`；未开始的旧 run 只取消自己；按 `runId` 的停止只作用于该 run 自己登记的受管子进程，不会停到另一设备上并发的执行。
- 停止可安全重试；`stopping` 与终态的重复请求都返回 200，`stopping` 会重新尝试设备停止，调用方仍需轮询到终态。
- 延后停止不是完成：`pendingStop`/`stopIntent` 只描述已受理的停止意图，run 仍 `running`。
- 停止先记录 run 意图再发设备命令。子进程未 spawn 时 pre-start gate 直接放弃启动并转 `stopped`；spawn 已发生但事件未处理时 `onStarted` 补发停止。
- 停止中正常退出记 `stopped`；以错误结束也按 `stopping` 优先记 `stopped`。不要在停止请求后把进程退出当作成功完成。
- 更新 run 共用同一停止矩阵；`accepted` 直接取消，`running` 终止受管更新子进程，终态为 `stopped`。
- 本地 `AbortController` 中止、页面卸载、浏览器断线都不等于停止，服务端继续执行。

### 4.1 日常流程

手动、Dashboard、cron 与 Agent 入口共用 `run_daily_flow` 与同一条生命周期：

| 入口 | 提交 | Run | 同步兼容 |
| --- | --- | --- | --- |
| `POST /api/agent/actions/run-daily-flow` | Agent API；`waitForCompletion` 默认 `true` | 是 | 默认同步返回整个流程结果 |
| `POST /api/agent/schedules/{scheduleId}/execute` | Web UI 手动、Dashboard 快捷及旧调用方 | 是 | 默认同步，响应保留原 `data` 并新增 `runId`/`run`/`pollUrl`/`stopUrl` |
| cron | `schedulerService.executeScheduledTaskFromCron` | 是 | 无 HTTP 调用方；Run 在流程开始前创建 |

- `waitForCompletion=false` 在取得租约并通过 pre-start gate 后返回 202，`data` 带 `accepted`、`scheduleId`、`totalSteps`、`runId`；占用或校验失败仍同步返回 409/400，run 记 `failed` 并释放键。
- 步间等待时子进程可为 idle，Run 保持 `running`，进度来自 `scheduleExecutionStatus`。
- 停止后不得启动下一项，最终 `stopped`，`result.summary.taskResults` 保留已完成项。
- 幂等键作用于 `run_daily_flow`；相同 key、`scheduleId` 与 `taskFlow` 重放同一 run。cron 没有键，每次触发都是新意图，并发由租约拒绝，被拒绝的触发留下 `failed` 记录。
- 完成通知与养成回写不属于执行本身：执行器只准备载荷，租约释放且终态落盘后才由调度入口触发；副作用失败只记日志，不改终态。
- 直接调用 `executeScheduleNow` 的入口（当前为 Telegram）没有 `runId`，以 `occupancy.state=external` 出现。
- Dashboard 快捷入口以 `waitForCompletion=false` 提交，前端控制器采纳响应 `runId`；全局展示只读 `runs/current`。
- 旧 `/schedules/{scheduleId}/execute` 的占用仍报 409 `AGENT_SCHEDULE_ALREADY_RUNNING`，校验失败改为 400 `AGENT_DAILY_FLOW_REJECTED`。

#### 4.1.1 执行计划链

`POST /api/agent/execution-profiles/plans/{planId}/execute` 与计划 cron 共用 `run_daily_chain`：一条 Run，严格按 `plan.profileIds` 顺序串行，前一配置的任务流结束并结算后才会启动下一配置。链的外层租约按首个配置的设备取锁，后续每个配置由执行器取得自身设备的租约；同设备仍串行，不同设备的其它执行不会被整条链阻塞。

| 场景 | 行为 |
| --- | --- |
| 计划注册 | 注册时快照 `profileIds`、各配置 `taskFlow` 与连接身份；之后修改文档不影响已触发的触发 |
| `failurePolicy=continue` | 记录失败配置的 `failed` 状态，继续下一个配置 |
| `failurePolicy=stop` | 不启动剩余配置，剩余项保持 `pending` |
| 用户停止 | 当前配置结束后终止，绝不启动下一配置，剩余项保持 `pending`，Run 终态 `stopped` |
| 配置间客户端切换 | 由各配置自己的 `taskFlow` 管理（例如 `closedown`/`startup`），链本身不注入额外关闭或启动步骤。`Waydroid`/`PlayCover` 预设下 `closedown` 会停掉 maa-cli 管理的外部运行时，后续配置必须自带 `startup` 才能恢复设备 |
| 配置成功判定 | 不只看流程的 `success`（它只表示未被停止）：`flowSummaryHasFailure` 命中 `failedCount`、`errors`、失败动作或掉落汇报失败即把该配置结算为 `failed`；跳过与 warning 不算 |
| 全部成功 | Run `succeeded` |
| 任一失败 | Run `failed`，`result.summary.profiles[]` 保留每个配置的完整 `FlowExecutionSummary`，`error.details.planId` 指向计划 |
| 完成副作用 | 每个完成执行的配置各发一条带配置名的通知（含判定为 `failed` 但跑完的配置，其成功任务仍回写智能养成）；失败配置由链汇总与 Run 错误体现；整条链释放租约且 Run 落盘后按配置逐个回写智能养成；前端只展示一条链汇总 |
| 重启 | 链 Run 由存储恢复转 `interrupted`，不续跑；计划 cron 由启动恢复按文档重建快照重新注册 |

运行中 `scheduleExecutionStatus.planId`/`currentProfileIndex`/`totalProfiles`/`profiles[]` 描述链进度，顶层 `currentStep`/`currentTask`/`taskResults` 始终指向当前配置；Run `progress` 复用同一投影。Run `input` 只存 `planId`、`planRevision`、`scheduleId` 与逐配置 `profileId`/`profileName`，完整 `taskFlow` 只存在注册快照与文档中。

### 4.2 作业集

作业集由服务端持有集合身份，全部模式共用 `run_copilot_set`；每个条目是同一 Run 下的步骤，不各自成为 Run。

| 模式 | 请求 | Run 行为 | 租约 |
| --- | --- | --- | --- |
| `continuous`（默认） | `POST /api/agent/copilot-sets/{setId}/execute` | 一个 Run 执行整个待办队列；同步默认返回旧响应，`waitForCompletion=false` 在取得执行权后返回 202 | 全程持有 |
| `manual` | 同端点，`mode=manual` | 首项后转 `waiting`，每次 `continue-copilot-set` 执行下一项 | 仅单项执行期间持有 |
| `app` / `cli`（旧） | 同端点 | 均映射为 `continuous`；旧的页面内连续与 maa-cli 连续不再有独立服务端语义 | 同 `continuous` |

- 未传 `mode` 的旧调用保持 `continuous`，响应保留 `plan`、`results`、`completed`、`pending`，新增 `runId`、`run`、`state`、`pollUrl`、`stopUrl`、`mode`、`summary`。
- 旧 `app` 模式的“失败继续/失败停止”属于页面编排，映射后沿用 `cli`：一个 MAA 命令失败即结束集合，Run 为 `failed`，未开始项保持 `pending`；不得重新引入页面逐项提交循环。
- `summary.taskResults` 的 `status` 为 `pending`/`running`/`success`/`failed`/`skipped`/`stopped`；`skipped` 是计划中未选中且此前未完成、本次不执行的条目。`progress.currentStep`/`totalSteps` 按本次队列 1 基编号，跳过项不参与。
- `summary` 用三个独立字段：`plannedEntries`（计划全部条目）、`queuedEntries`（本次执行队列）、`totalEntries`（恒等于 `taskResults.length`）。成功比例按 `queuedEntries` 计算，不得用 `totalEntries` 作分母。
- `summary.delegation` 只在尝试过原生 `maa copilot` 时出现，`outcome` 区分 `native-*` 与 `fallback-*`；字段与回退判据见[后端外部集成](backend-integrations.md#原生-copilot-委托)。
- MAA 命令失败时 Run 为 `failed`，保留旧错误码 `COPILOT_PLAN_FAILED`（422）与 `details.summary`；停止时 `stopped`，已完成项 `success`，未开始项 `pending`；组间检查停止意图。
- `manual` 等待返回 200，`data.waitingForNext=true`、`data.nextEntry`，`run.state=waiting`，`progress.phase=waiting_for_next`；等待不持有租约。继续必须带 `runId`；租约被占用返回可重试 409 `MAA_EXECUTION_BUSY`，不消耗下一项；停止后 continue 返回 `alreadyTerminal`。
- `manual` 条目失败记录在 `summary`，集合继续等待；全部尝试完毕 Run 为 `succeeded`，整体成败由 `failedCount` 判断；集合级错误才使 Run 为 `failed`。
- 两种模式都支持幂等键（作用于 `run_copilot_set`）；continue 不创建新 run，也不使用独立键；重复 continue 返回 409 `AGENT_COPILOT_SET_NOT_WAITING`。
- 计划获取失败返回 502 `AGENT_COPILOT_SET_UNAVAILABLE`（执行前拒绝）；无效 `mode`/`selectedIndexes`/`options` 返回 400；未知 `raid` 回退 `normal`。
- 集合会话在进程内；重启后活动集合 run 转 `interrupted`，等待中的集合不自动续跑，continue 返回 409 `AGENT_COPILOT_SET_SESSION_LOST`，页面必须重新提交。浏览器刷新、页面隐藏或断线只影响观察。

### 4.3 显式作业队列

Web UI「作业队列」以显式条目提交，创建 `operationId=run_copilot_queue`、`metadata.taskType=copilot-queue` 的 Run。端点与请求字段见 [Agent API](../api/agent.md#作业队列执行)。

| 模式 | 行为 | 租约 |
| --- | --- | --- |
| `continuous`（默认；旧 `app`/`cli` 同义） | 一个 Run 按顺序执行全部条目；`failurePolicy=stop` 首项失败后不执行后续，`continue` 记录失败后继续 | 全程持有 |
| `manual` | 首项后转 `waiting`；每次 continue 执行下一项，skip 把下一个 pending 项标为 `skipped` | 仅单项执行期间持有 |

- 条目 1–50 项，`clientId` 在请求内唯一；`source=prts` 按 `copilotId` 取作业，`source=file` 只接受受管 `copilot-imports/` 内的绝对 `.json` 路径，服务端解析后写入队列计划目录，不把用户路径交给 MaaCore。
- `auto` 按 `difficulty` 展开：缺省、`0`、`1` 为普通，`2` 突袭，`3` 两者；双模式按输入顺序展开相邻的 `normal`、`raid` 步骤，预设编队只展开普通。步骤共用来源的 `clientId`/`itemIndex`，用 `mode` 区分；计划写入 `copilot-plans/queue-<queueId>/`。
- 连续模式按相邻步骤编队分批作为 `copilot_list` 执行，失败时按本批回调确认已完成步骤与失败位置，继续时从确认位置之后接续；无法确认执行位置时以执行错误结束，避免重复开战。
- 队列不写 `copilot-progress.json`，历史通关不参与；运行中 `run.progress` 含 `queueId`、`name`、`mode`、`failurePolicy`、`phase`、`currentStep`/`totalSteps`、`currentClientId`、`nextEntry`、五类计数与 `taskResults[]`。
- 终态 `run.result.summary` 含 `queueId`、`name`、`mode`、`failurePolicy`、`totalEntries`、成功/失败/跳过/停止/待执行计数、`durationMs`、`errors[]` 与 `taskResults[]`；`totalEntries` 统计展开后的步骤（最多 100 步），与 `taskResults` 长度一致。
- 条目失败不把整个 Run 置为 `failed`：按策略完成后 Run 结算为 `succeeded`，失败事实保留在 `failedCount`、`errors` 与 `taskResults`；只有计划构建、持久化或执行级错误才使 Run 为 `failed`。该映射暂保留现状。
- `manual` 等待不持有租约；继续被占用返回可重试 409 并保持 `waiting`；等待期间 skip 只改下一个 pending 项；没有 pending 时结算 `succeeded`。
- 停止复用目标 Run 停止：`waiting` 直接 `stopped`，未开始项 `pending`；`running` 转 `stopping`，当前项结束或下一项前退出。停止后 continue/skip 返回 `alreadyTerminal` 或 `AGENT_COPILOT_QUEUE_NOT_WAITING`。
- 队列会话在进程内；重启后活动队列 run 转 `interrupted`，continue/skip 返回 `AGENT_COPILOT_QUEUE_SESSION_LOST`（409），页面应重新提交。
- 幂等键作用于 `run_copilot_queue`；continue/skip 不创建新 run。队列与作业集一样只使用一个身份，不按条目拆分子 Run。

## 5. 边界契约

### 5.1 断线未知

- 网络失败、超时、离线或无法解析的响应都表示**未知**，不是失败、完成或停止；UI 不得把已知 `running` 清成 idle。
- 重连先按已知 `runId` 查询；没有身份时读 `runs/current`：`run` 是当前活动执行，`activeRuns` 暴露其他 accepted 意图，`lastRun` 只是最近终态且不是身份安全的。
- 调用方应在提交时保存 `runId` 到终态；无法恢复身份时标记未知并要求用户确认，不能自动假定成功或重提。
- `404` 表示未知或已过保留期，不是成功；重启后的活动 run 变为 `interrupted`，应展示该终态与 `recovery.deviceState=unknown`。
- 没有推送通道；轮询间隔、超时与退避由客户端决定，但不得改变上述判定。

### 5.2 外部占用

- 协作占用通过锁文件表达。租约不可用返回 409：通用执行 `MAA_EXECUTION_BUSY`，日常流程 `AGENT_EXECUTION_BUSY`，旧定时接口 `AGENT_SCHEDULE_ALREADY_RUNNING`；`details.owner` 给出占用者。锁文件先写临时文件再用 `link()` 原子发布，可见即完整；空文件、无法解析或缺 PID 的锁按 `unknown` 拒绝获取，不能当 `stale` 回收。
- 设备执行按连接地址派生的 `deviceKey` 分片：同一设备（含指向同一模拟器地址的多个配置）共用一把锁保持串行，不同设备使用不同锁文件，可真正并发。基础锁与设备锁双向校验：设备执行先发布设备锁再要求基础锁空闲；维护命令与无配置入口先发布基础锁再要求所有设备锁空闲。任一侧都先创建自己的锁再检查对侧，因此同设备执行与 Core/资源更新不会并发，不同设备之间不互相阻塞。`resolveConnection` 只接受显式配置 id；需要“当前配置”语义的入口使用 `resolveActiveConnection`，没有活动配置时直接报错，不回退固定 profile。
- 租约层的并发不等于流程层的并发：**日常流程与计划链执行器仍是进程内单实例**，`executionStatus`、停止信号与进度为共享状态，第二个流程即使拿到另一台设备的租约，也会被 `runTaskFlow` 的「已有任务流程正在执行」拒绝；当前真正能跨设备并发的是 `run_task`、理智作战、作业集/队列与识别类命令。
- 租约快照不带 `deviceKey` 时聚合全局锁与全部设备锁：任一存活持有者优先报 `held`，其次是 `unknown` 与 `stale`，因此 `occupancy.lease` 不会把有设备正在执行的实例显示为空闲。
- 对纳入 Run 的入口，占用属于执行前拒绝：run 为 `failed`，幂等键释放，可用同键重试。
- 未纳入 Run 的执行（Telegram、自动更新定时任务、直接调用 `run-task` 的旧调用方）也持有租约：此时 `run=null`、`activeRuns` 为空，但 `occupancy.state=external`，`sources` 含 `task`/`schedule`/`lease`。不能因 Run 为空就认为设备空闲。维护类动作没有配置上下文时使用基础锁，并经双向校验与全部设备执行互斥。
- `lease.state=held` 表示 PID 仍存活；`stale` 可回收；`unknown` 必须按未知处理。
- 租约只约束协作进程；用户或其他工具直接用 MAA/ADB 操作设备不会被检测。PID 存活即视为占用；服务异常退出后旧 MAA 子进程可能仍在运行，回收租约不代表设备已释放。

### 5.3 manual 等待

1. 等待期间不持有租约，其他客户端可合法占用；占用时 `occupancy.state=external`，run 仍 `waiting`。
2. 页面隐藏、刷新后仍可观察：`activeRuns` 包含该 `waiting` run，`progress` 给出 `phase=waiting_for_next`、`nextEntry` 与逐项结果。
3. 继续时重新获取租约；被占用返回可重试 409，保持等待态，不丢已完成条目与选中范围，不消耗下一项。
4. 等待期间停止必须结束集合 run 并阻止下一项；重复停止返回同一终态。
5. 逐项结果、失败汇总与“是否继续”都归属集合 `runId`，不是页面闭包。
6. 重启后等待中的集合转 `interrupted`，不能自动恢复“下一项”；页面应重新选择并提交。

与日常流程的步间延迟区分：后者由服务端流程持有租约，延迟只是流程内部推进；manual 等待是释放租约、等待外部确认的独立阶段。

### 5.4 重启与关闭

- 启动时恢复 Run 存储：终态保留；所有活动记录改为 `interrupted`，写入 `error.details.reason=server_restart`、`previousState` 与 `finishedAt`，不自动续跑。
- `interrupted` 额外返回 `recovery`：`source`、`previousState`、`executionResumed=false`、`deviceState='unknown'`；只恢复记录与终态，不恢复执行。
- 定时任务由运行时初始化按已保存配置重新注册，与被中断的 Run 无续跑关系。
- 定时触发源停止、替换或禁用时不能静默丢弃 `job.destroy` 失败：停止返回 `success:false`，替换/禁用保留新状态但返回失败与逐时间点 `errors`。
- Run 存储损坏、版本不支持或启动恢复失败时，纳入 Run 的执行接口保持关闭（503）；JSON 语法损坏与形状/版本错误均为不可重试的 `AGENT_RUN_STORE_INVALID`，仅磁盘临时错误为可重试的 `AGENT_RUN_PERSISTENCE_FAILED`。
- 正常关闭先 draining 再收尾：新提交被拒绝，活动 run 收到停止意图，子进程收到 SIGTERM（预算不足升级 SIGKILL），流程/作业集/队列在下一项前退出。关闭只处理本实例的内存记录与进程内任务，不按端口终止其他进程。
- 关闭预算内等待结算，实际结果决定终态；预算耗尽仍未结算的记 `interrupted`（`server_shutdown`）。Run 存储在退出前等待落盘；落盘或收尾失败使关闭摘要 `ok=false` 并以非零码退出。重复信号复用同一次关闭。
- 异常退出由下次启动把残留活动记录转为 `interrupted`（`server_restart`）。任何退出都不保证已 detach 的 MAA 子进程终止。
- 关闭顺序、draining 503 码与预算细节见[服务端运行时与持久化](backend-runtime.md#启动就绪与关闭)。

## 6. 执行入口覆盖

| 入口 | 端点/调用方 | Run | 租约 | 进度来源 |
| --- | --- | --- | --- | --- |
| 启动游戏 | `actions/start-game` | `start_game` | 命令期间 | run 进度 |
| 理智作战 | `actions/fight` | `fight` | 逐关全程 | run 进度 |
| 单任务/通用任务 | `actions/run-task` | `run_task` | 命令或多任务数组期间 | run 进度 |
| 日常流程（Agent） | `actions/run-daily-flow` | `run_daily_flow` | 流程全程 | schedule 投影 |
| 日常流程（Web UI / Dashboard / cron） | `schedules/*/execute`、调度器 | `run_daily_flow` | 流程全程 | schedule 投影 + `schedule.runId` |
| 执行计划链（HTTP / cron） | `execution-profiles/plans/{planId}/execute`、计划调度 | `run_daily_chain` | 整条链全程持有首配置设备租约，各配置另取自身设备租约 | schedule 链投影 + `schedule.runId` |
| 作业集（continuous/manual） | `copilot-sets/{id}/execute`、`continue-copilot-set` | `run_copilot_set` | 全程 / 单项 | run 进度 + `summary` |
| 显式作业队列（continuous/manual） | `copilot-queues/execute`、`actions/continue-copilot-queue`、`actions/skip-copilot-queue-entry` | `run_copilot_queue` | 全程 / 单项 | run 进度 + `summary` |
| 逐项 `run-task` | `actions/run-task` | 每项是，集合整体否 | 每项命令期间 | 每项 run |
| 旧断点迁移 | `maa-task-flow-execution` | 否，只关联已有 run | 不获取 | 所关联 run |
| 仓库/干员识别 | `actions/run-task`（`Depot`/`OperBox`） | 是 | 命令期间 | run 进度 |
| 材料数据更新 | `actions/fetch-training-materials` | 否 | 不占设备租约 | 无 |
| 核心/CLI/资源更新 | `actions/update-*` | `update_core`/`update_cli`/`update_resources` | 全程 | 受管更新子进程 |
| 自动更新 | 定时任务 | 否 | 全程 | 无 |
| Telegram 指令 | `telegramBotService` | 否 | 命令期间 | 无 |
| 预览/截图/连接测试 | `/webrtc/*`、`/screen/screenshot`、`test-connection` | 否 | 不属于设备自动化 | 预览会话或即时响应 |

补充判定：

- `setupSchedule`/`stopSchedule`、`apply-training-plan`、配置保存是配置写入，不产生 run。
- `run-task` 的 `command=activity|list` 强制同步；`{tasks:[...]}` 在同一 Run 内按数组顺序执行，共享租约；单项失败后继续，最终 Run 为 `failed` 且 `error.details.tasks` 保留逐项结果；停止后不启动剩余任务。
- WebRTC 启停、截图与连接测试只管理预览基础设施，不参与执行租约。
- 只有四个 Agent 执行动作（`start_game`、`fight`、`run_task`、`run_daily_flow`）在 manifest/OpenAPI 声明 `producesRun`。
- `schedules/{id}/execute`、`copilot-sets/*`、`copilot-queues/*` 面向 Web UI，未在 Agent manifest 广告，但与其他执行共享租约与快照。
- 定时流程与 HTTP 入口使用同一租约，同一时刻只有一个流程能进入 pre-start gate。
- 资源热更新在实例内 single-flight：已有更新时后到请求不排队、不复用结果，创建 Run 后立即返回 409 `AGENT_MAA_RESOURCE_UPDATE_IN_PROGRESS`，被拒绝的 Run 记 `failed` 并释放键。

## 7. 前端执行控制器

`task-execution` 是跨页面微域：命令提交、Run 查询、目标停止与观察循环都归它。控制器是模块级单例，由 `app/App.tsx` 启动，页面隐藏、Activity 清理或订阅组件卸载都不会停止观察。

| 能力 | 归属 | 不负责 |
| --- | --- | --- |
| 提交执行并传 `Idempotency-Key` | `features/task-execution/api/index.ts` + `ExecutionController` | 页面表单校验、业务参数拼接 |
| 读取 `runs/current` / 按 `runId` 查询 | `features/task-execution/api/runs.ts` | “设备是否空闲”以外的业务含义 |
| 保存调用方自己的 `runId` | `ExecutionController` | 持久化 Run 记录（服务端） |
| 停止指定 run | `runs.ts#stopRun` + `stopTrackedRun` | 旧页面按 `tasks/status` 的停止确认 |
| 连接健康 | `runtime-status` 的 `useBackendStatusMonitor` | 从探针推断运行状态 |
| 全局运行展示 | `runtime-status` 消费 `summarizeRunStatus` | 复制 Run 记录或由页面写运行字段 |

控制器不反向依赖 `runtime-status`，也不新增可写业务真相：观察全部来自服务端快照，控制器只保存调用方身份与最近快照。

### 7.1 公开面

API 导出：`getRunSnapshot(signal?)`、`getRun(runId, signal?)`、`stopRun(runId, options?)`、`executeCommand(..., options?)`（`options.idempotencyKey` 写入请求头）、`executePredefinedTask`/`executePredefinedTaskArgs`（末位可选 options）、`getTaskStatus`/`stopTask`（旧投影与旧式停止，页面不再调用）。`stopRun` 只在显式传 `mode` 时发送 JSON body。

类型 `RunState`、`AgentRun`、`RunSnapshot`、`RunOccupancy`、`RunLease`、`StopRunResult` 与 OpenAPI Run schema 对齐；`StopMode`/`RunStopIntent` 描述停止意图，`pendingStop` 与活动 run 的 `progress.stopIntent` 是同一意图的两种投影。`isActiveRunState`/`isTerminalRunState`/`findRunById` 提供不依赖页面状态的判断。

控制器方法：`start()`（引用计数启动，返回的释放函数只停止本地观察）、`refresh(reason?)`、`beginExecutionIntent(operationId, { idempotencyKey?, scope? })`（重试必须复用同一 intent）、`settleExecutionIntent`（只允许最新 intent 更新身份）、`submitExecution(operationId, request, options?)`、`adoptSubmission(response, operationId, { scope? })`（采纳域端点返回的 `runId`）、`observeRun(runId|null, operationId?, scope?)`、`stopTrackedRun(options?)`（无身份返回 `null`，不退化为旧式停止）、`abortObservation()`/`resumeObservation()`、`useExecutionObservation()`、`useExecutionSnapshot()`、`summarizeRunStatus(state)`。

控制器状态：`phase`（`idle`/`syncing`/`live`/`disconnected`/`offline`/`suspended`）、`identity`（`none`/`tracked`/`unknown`）、`submission`（`idle`/`pending`/`accepted`/`rejected`/`unknown`）、`snapshot`（失败时不清空）、`trackedRunId`/`trackedRun`、`trackedScope`、`hasActiveRun`、`occupancy`。轮询间隔：活动或提交在途 2s，空闲 30s，断线重试 10s；`beginExecutionIntent` 立即刷新一次快照，让全局展示尽早看到服务端可能已创建的 run。

`useRunStatusProjection` 在 `App` 中调用一次，订阅控制器并把 `summarizeRunStatus` 写进 `statusStore.runStatus`：`running`（含 `stopping`，有 `stopIntent` 时标签为等待战斗结束）、`waiting`（唯一活动 run 是等待下一关）、`occupied`（`occupancy.state=external`）、`unknown`（观察断线或 `occupancy.state=unknown`）、`idle`。`statusStore` 只保留阶段、身份、标签与进度说明，不复制 `AgentRun`。用户可见结果与一次性提示走 `shared/notifications` 的 `notify`；有页内进度 UI 的执行域不发 `notifyProgress`。连接监测器只在投影进入忙态时把探针间隔调到 2s，且只写连接健康。

### 7.2 身份、幂等与旧响应

1. 每次逻辑提交用 `beginExecutionIntent` 取一个幂等键；同一重试复用 intent，不生成第二个键。
2. 提交响应通过 `data.runId` 取身份，`data.run` 可用时立即作为 `trackedRun`；没有 `runId` 的旧同步响应不伪造身份。
3. 身份写入 `localStorage['la-pluma-execution-identity-v1']`，保留到 run 进入终态；终态后清除持久化身份，本次会话仍可展示最后记录。
4. `scope` 是调用方领域标签，随身份持久化，只用于判断 run 是否本页面发起；不是服务端字段，不参与幂等分区。一个域不应把其它域 `scope` 的 run 展示成自己的。身份同时保存 `operationId`（`trackedOperationId`），让同一流程的多个入口认领同一次执行：自动化页按 `run_daily_flow`/`run_daily_chain` 判定，其余域按 `scope`。
   `run_daily_flow` 代表当前执行配置，自动化页同时要求 `trackedProfileId` 与该配置一致：切换配置后不再展示、锁定或停止上一配置的 run。`run_daily_chain` 按 `plan.profileIds` 串行跨越多个配置，提交时的活动配置不是它的归属，因此只按 `scope` 与 `operationId` 认领，切换配置后仍由计划卡继续观察与停止。
5. `settleExecutionIntent` 只接受最新 intent 的响应；较早提交即使更晚返回也不覆盖新 run。较早的快照响应由序列号丢弃。
6. `stopRun` 始终携带 `runId`；终态旧 run 只返回 `alreadyTerminal`，accepted 会被取消而不发设备命令，并发设备的其它 run 按各自 `runId` 独立停止。

### 7.3 观察、断线与停止

- 启动/重连/恢复观察时先按已知 `runId` 查询，再读 `runs/current`；没有身份时只读快照。
- 网络失败、超时、响应无法解析与离线都是 `disconnected`/`offline`，不是失败或完成；已有 `snapshot`、`trackedRun`、`hasActiveRun` 原样保留。
- `online`、窗口 `focus`、`resumeObservation` 只恢复观察，不重新提交。
- 按 id 查询 404 时标记 `identity:'unknown'` 并删除持久化身份，保留最后记录展示，不解释为成功。
- `lastRun` 只用于展示；只有 `trackedRun` 或显式 `observeRun` 代表本客户端的执行。
- 进程 idle、`tasks/status.isRunning=false`、页面卸载或轮询失败都不能写成完成。

| 操作 | 调用服务端 | 影响执行 | 用途 |
| --- | --- | --- | --- |
| `stopTrackedRun({mode:'now'})` | 是 | 记录停止意图并停止设备任务 | 用户明确终止，或取消等待战斗结束 |
| `stopTrackedRun({mode:'after-combat'})` | 是 | 战斗结束后停止；无法判定时退化为立即停止 | 等待战斗结束 |
| `abortObservation()` | 否 | 只取消本地请求与定时器，保留快照 | 暂时不再观察 |
| `start()` 的释放函数 | 否 | 引用计数归零后停止本地观察 | 应用卸载或测试清理 |
| 提交的 `AbortSignal` | 否 | 只放弃本地 HTTP 响应，服务端可能已接受 | 页面取消等待 |

停止后仍需观察到终态；重复停止安全。`mode=after-combat` 只有服务端确认战斗时才受理，响应带 `pendingStop`，活动 run 的 `progress.stopIntent` 保持到进入 `stopping`；没有 `pendingStop` 表示已退化为立即停止。

### 7.4 各域接线

各域通过控制器提交并订阅同一份快照，`scope` 区分发起方：`automation`（按 `trackedOperationId` 为 `run_daily_flow` 或 `run_daily_chain` 认领；前者还要求配置匹配）、`combat`、`dashboard`、`statistics`、`roguelike`；设置更新通过 `adoptSubmission` 采纳 `runId`。页面级按钮状态、进度投影与焦点规则归各领域文档；控制器只保证提交、观察、按身份停止与身份持久化。

各页面层面的面板组合、表单与视觉契约见[领域与运行时契约](../README.md#领域与运行时契约)；兼容入口与移除条件见[前端兼容入口与移除规则](frontend.md#兼容入口与移除规则)。
