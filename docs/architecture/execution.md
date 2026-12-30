# 执行身份与生命周期

本文件拥有 Run 身份、状态机、停止语义、计划链、设备占用以及前端执行控制器的边界；HTTP 字段见 [HTTP API](../api/http.md)，服务端持久化见[服务端运行时与持久化](backend-runtime.md)。

## Run 是唯一执行事实

一次设备执行由服务端 Run 记录表示，身份是服务端生成的 Run ID。`GET /api/runs/{runId}`、`GET /api/runs?state=active|terminal` 是页面、Agent 与 Dashboard 的共同事实来源；浏览器请求返回、断网、页面卸载或 Core 子任务 idle 都不构成完成信号，只有 Run 终态（`succeeded`/`failed`/`stopped`/`interrupted`）表示完成。

| 状态 | 含义 |
| --- | --- |
| `queued` | 已受理，等待设备/Core 队列 |
| `running` | 正在执行步骤或持有 Core 任务 |
| `paused` | `pauseAfterEach` 的步骤边界，服务端持久化等待 `continue`/`skip`；关闭页面不会结束等待，断网不会重试 |
| `stopping` | 已请求停止，等待当前 Core 任务/屏障收尾 |
| `succeeded`/`failed`/`stopped`/`interrupted` | 终态，不可变；重复终态幂等，越级迁移冲突 |

Step 状态为 `not_started`、`running`、`succeeded`、`failed`、`skipped`、`stopped`、`unknown`。`result.completion` 为 `complete|partial|none`，`result.summary` 给计数；`unknown` 必要步骤导致 `interrupted`，绝不自动重试。启动恢复把遗留非终态 Run 转 `interrupted`（`recovery.source=server_restart`、`previousState`、`deviceState=unknown`），执行恢复后不自动续跑；`paused` 同样转 `interrupted`，重新打开页面只能观察或重新提交。

### 创建、幂等与资源许可

- `POST /api/runs` 必须携带 `Idempotency-Key`，作用域按 `tokenId` + `operationId` + profile 隔离；同键同输入跨重启重放原 Run（响应头 `Idempotency-Replayed: true`），同键不同输入返回冲突。步骤直接是 Core 任务类型与参数；`onFailure` 默认 `stop`，`continue` 可继续必填失败后的可选步骤。
- `dryRun:true` 返回 `PlanPreview`（编译后的步骤、warnings 与资源需求），不落库、不取设备；Fight 的 `medicine`/`stone` 默认 0，非零需 admin 角色与 `allowResourceConsumption:true`（缺失返回 422 `validation.resource_consumption_required`），并写结构化审计事件。设备忙返回 409 `execution.busy` 且不消耗幂等键。
- 成功创建返回 202 裸 Run 资源与 `Location`；`operationId` 保留领域语义（如手动任务流程 `run_daily_flow`、通用 `run_task`、计划链 `run_daily_chain` 等，前端通过适配器映射旧展示模型）。
- `POST /api/profiles/{profileId}/execute` 以 `run_daily_flow` 创建单 profile `taskFlow` 的独立 Run：不创建或引用计划，输入快照不写 `planId`/`planName`/`planRevision`/`profiles[]`，因此不产生链进度；taskFlow 编译与计划共享周计划、每日一次、伪任务与 Fight 多关卡规则，Fight 含 `medicine`/`stone` 时同样要求 admin 角色并写审计日志。

### 停止与继续

- `POST /api/runs/{runId}/stop` 幂等：终态返回 `alreadyTerminal`，`stopping` 返回 `alreadyStopping`。`queued`/`paused` 直接终态 `stopped`，不等待 Core 停止事件；`running` 进入 `stopping` 并等待当前任务结束（`stop-before-start` 屏障覆盖启动前/已启动未取任务等竞态，不会无限等待 `TaskChainStopped`）。
- `mode` 缺省 `now`；`afterCombat` 仅当 Run 包含 Roguelike/Reclamation 步骤时受理，否则 422 `validation.after_combat_unsupported`。等待期间 Run 保持 `running`、`progress.stopIntent` 暴露等待意图；服务端在判定战斗结束后切到 `stopping`（无法判定则退化为立即停止），不会把等待意图当成终态。
- `POST /api/runs/{runId}/continue` 仅接受 `paused`，将其转 `queued` 并重新入队；`POST /api/runs/{runId}/skip` 仅接受 `paused`，将下一个 `not_started` 步骤标为 `skipped`（`reason=user_skip`）并继续/结算；其它状态返回 409 `run.state_conflict`，无待跳过步骤返回 409 `run.no_pending_step`。前端 `stopTask()` 只是兼容旧导出的循环停止活动 Run，新调用一律按 `runId` 操作。

### Profile 与计划链

- profile 是账户/执行作用域（连接、`instance_options`、`taskFlow`、账户数据与输入快照）；active profile 至多且至少一个（有 profile 时）。`plan` 绑定有序 `profileIds`、`failurePolicy`、`schedule`，计划执行创建单一 `run_daily_chain` Run：按顺序跨 profile 串行，以首个 profile 连接派生 `deviceKey`，创建时检查一次 `DeviceBusy` 并在整个 Run 期间保持该占用（不按配置释放/重取）；`stop` 在失败后停止，`continue` 记录失败并继续后续步骤；用户停止后剩余配置保持 `pending` 不启动。profile 连接包含 `runtimeStart`：`auto`（默认/缺失同 `auto`，对账时按需拉起 Waydroid/PlayCover 运行时）或 `manual`（对账只探测不拉起），以及 `runtimeStop`：`never`（默认，不主动停止外部运行时）或 `onCloseDown`（本 Run 的 CloseDown 步骤结束后停止 Waydroid 会话或退出 PlayCover 游戏 App）。
- 链进度放 `progress.planId`、`currentProfileIndex`、`totalProfiles`、`profiles[]`；服务端 `progress.currentStep`/`currentType` 指向当前执行步骤，`currentTask`/`taskResults` 是前端 `runMapping` 补充的旧模型投影字段（`taskResults` 映射全部 `steps`）。终态 `result.summary.profiles[]` 保留每个 profile 的结果/状态/摘要与失败信息，`result.summary` 另含 `planId`/`planName`、汇总计数、`actions`/`errors`/`taskResults`/`summaries` 与 `stopped` 标记，`result.message` 保留链终态消息。配置间客户端切换由各 profile 的 `taskFlow`（StartUp/CloseDown 等）负责，链不注入隐式步骤；taskFlow 中启用的 StartUp（优先）或 CloseDown 显式 `client_type` 传播给同一流程后续任务。
- 调度器使用 cron 按计划 `timezoneProfileId`（缺省首 profile）的 `clientType` 时区注册 `times`，`pausedTimes` 不注册；设备对账前不触发。周计划/每日一次按每个 profile 自己的 connection `clientType` 游戏日（04:00 时区）与 `daily_task_marks`（保留 35 天）在编译/触发时跳过并记录原因。触发幂等键含 `cron:<slot>`，前一次未完成不重复触发；注册失败写 `last_error`，不自动补跑。
- 设备启动后后台自动对账并按 5 秒重试，对账成功前调度触发跳过、`/readiness` 503；Waydroid/PlayCover 对账在 `runtimeStart=auto` 时先按需拉起运行时再判定 `idle`，`manual` 时只探测不拉起。Run 创建不要求先手动对账，执行每一步前按 profile 适配 Waydroid/PlayCover 运行时（按需启动并解析地址）再调用 Core 连接设备；CloseDown 步骤结束（无论成功/失败）后按 `runtimeStop` 停止运行时；运行时启动失败该步骤记录 `execution.runtime_failed`，普通 ADB 路径无法解析记录 `execution.connect_failed`。Core 发出 `SubTaskStart`/`details.task=OfflineConfirm` 且当前步骤 profile `autoReconnect=false` 时复用现有停止流程让 Run 终态化为 `stopped`；`autoReconnect=true`（或缺省）不做额外停止或强制重连。Core 会话故障会中断活动 Run 并令设备回到 `unknown`。

## 作业集与队列

前端 `/app/combat` 把作业集与作业队列统一映射为多步骤 Run，页面本地元数据（`la-pluma-combat-run-meta-v1`）记录条目与 step 对应关系以重建展示，不把元数据当服务端终态：

- 作业集：选中条目编译为一个或多个 `Copilot`/`SSSCopilot` step（多作业集内 `copilot_list` 或逐 step），连续模式一次跑完，手动模式用 `pauseAfterEach:true` 在条目边界进入 `paused`，页面用 `continue`/`skip` 推进；单次设置/队列使用独立 Run。作业集提交可选携带 `copilotProgress`（`setId` 与 `stepIndex`→`entryKey` 映射），对应 step 成功时由服务端按 Run profile 写入 `copilot_progress`，不依赖浏览器存活，失败/停止/跳过不写。服务端 `progress.copilot` 暴露每 step 的条目状态（`not_started`/`loaded`/`observed`/`unverified`/`failed`/`stopped`）；前端把 `observed`/`unverified` 视作成功展示但保留不确定语义，失败保留错误。
- 队列：按条目展开为多 step，`onFailure` 对应失败策略 `stop`/`continue`；手动模式同样依赖服务端 `paused` + `continue`/`skip`，页面关闭不停止设备任务。`run_copilot_set`/`run_copilot_queue` 仍是当前提交使用的操作标识；缺少本地元数据或旧进度形状的 Run 使用回退解析展示。
- Copilot 作业文件必须先导入受管目录；PRTS 搜索/作业集展开由 Go 服务端缓存并返回 `copilot_list`/元数据，前端构造 `Copilot` 参数（`filename`、`copilot_list`、`loop_times`、`formation`、`raid` 等）。Box 匹配基于目标 profile 的 OperBox 快照，缺失不伪造匹配结果。

## 前端执行控制器与适配

- `features/task-execution` 的 `ExecutionController` 是唯一执行提交/观察所有者：持久化当前 tracked run 身份（localStorage），提交用幂等键防重复，观察 `GET /api/runs` 快照并合并为页面既有 `AgentRun`/`RunSnapshot`/`RunProgress` 模型；取消/断网/页面隐藏只影响观察，不推断失败或完成。
- 页面域（自动化/Dashboard/肉鸽/作业/统计识别）按 profile 匹配 tracked run，只观察、继续、停止当前配置发起的 Run；切换 profile 后上一配置的普通 Run 不在本页执行投影中，但后台仍在服务端继续。链式 Run（`run_daily_chain`）按计划归属，自动化与 Dashboard 按 scope 和 operationId 认领，不要求与当前 profile 匹配，切换配置后仍继续观察和停止。老 `RunProgress` 字段（`currentTask`/`currentEntry`/`nextEntry`/`phase`/`stopIntent`/`taskResults` 等）由 `task-execution/api/runMapping.ts` 从新 wire 形状投影，不改变组件契约。
- 执行身份 localStorage key 保留既有前缀（`laPlumaToken`、`preview-storage`、`lpn-ui` 等）；旧自动化断点键只读迁移，行为见[前端架构与所有权](frontend.md)。历史 Run 若不含新投影字段按缺失展示，不推断成功；service worker 与页面刷新只恢复观察。
