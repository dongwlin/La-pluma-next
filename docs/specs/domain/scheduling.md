# 日常流程与定时触发

本文件维护日常任务流的计划构建、步骤执行、结果聚合、cron 注册与完成副作用。

## 模块分工

- `scheduleFlowPlan.ts`：纯计划构建，校验任务流并把条目构建为 MAA 命令或动态任务配置；不读设备连接、用户配置或通知状态。
- `scheduleFlowExecution.ts`：流程执行器，按步骤下发命令并持有停止信号与执行状态；设备命令、通知、掉落记录与养成回写全部经端口注入。
- `scheduleFlowResult.ts`：纯结果聚合，从命令输出解析任务总结与掉落汇报结论，生成完成消息与汇总。
- `scheduleTaskProgress.ts`：把每个任务的步骤结论投影为轮询快照条目。
- `planChainExecution.ts`：执行计划链编排，按注册快照串行执行各配置、落实失败策略与停止语义，并维护链进度投影。
- `scheduleTriggerService.ts`：cron 注册表，注册/替换/停止 cron、计划链与自动更新作业；回调只调用注入的执行入口。
- `scheduleSmartTrainingService.ts`：流程结束后的智能养成关卡回写。
- `scheduleExecutionPorts.ts`：把 MAA/ADB、日志检查点、通知与存储接线到执行端口。
- `schedulerService.ts`：组装入口，创建进程内唯一执行器与触发注册表，保留公开入口与 Run 结算。

## 执行配置与计划

执行配置文档固定为 `data/user-configs/execution-profiles.json`（`version: 2`），由 `executionProfileService` 独占读写：`profiles[]` 持有 `{id,name,taskFlow}`，`plans[]` 持有 `{id,name,profileIds,failurePolicy,schedule,timezoneProfileId}`，顶层 `activeProfileId` 指向当前配置。`id` 是服务端生成的 UUID v4，创建后不可变；`name` 是展示名，忽略大小写全库唯一。文档带单调递增 `revision`，保存与切换都要求调用方携带 `expectedRevision`，不一致返回 409。计划 `schedule` 为 `{enabled,times,pausedTimes}`：`times` 是参与注册的启用时间，`pausedTimes` 保留本设备被单独停用的时间点。

`GET /api/agent/execution-profiles` 返回完整文档；`PUT` 保存文档并分别返回文档保存结果与每个计划的定时注册结果，注册失败不回滚文档，已移除计划的 cron 同步停止；对账只处理 `kind=plan` 的注册，不触碰自动更新与旧 `/schedules` 注册；`POST /api/agent/execution-profiles/active` 只改 `activeProfileId`；`POST /api/agent/execution-profiles/plans/:planId/execute` 按计划快照顺序执行各配置的任务流，终态由 Run 结算。计划 `id` 同时是 `scheduleId`，cron 注册与手动执行都保留同一身份。

计划定时按计划整体注册：注册时快照 `profileIds`、各配置的 `taskFlow` 与连接身份，之后修改配置文档不影响已触发的执行；保存成功与注册失败在同一响应里分别报告。计划触发走 `run_daily_chain`：一条 Run、一个设备租约，严格按 `profileIds` 顺序串行，前一配置结束后才启动下一配置。`failurePolicy=continue` 记录失败并继续，`stop` 不启动剩余配置；用户停止后当前配置之外的剩余项保持 `pending`，绝不启动下一配置。配置之间的客户端切换完全由各配置自己的 `taskFlow` 负责（例如 `closedown`/`startup` 任务），链不注入额外步骤。**配置成功不取决于流程自身的 `success`**（那只表示未被停止）：`flowSummaryHasFailure` 命中 `failedCount`、`errors`、失败动作或掉落汇报失败就把该配置结算为 `failed`，跳过与 warning 不算。全部配置成功结算 `succeeded`；任一失败结算 `failed`，终态 `result.summary.profiles[]` 保留每个配置的完整 `FlowExecutionSummary`；用户停止结算 `stopped`。运行中 `GET /api/agent/schedules/execution` 的 `planId`、`currentProfileIndex`、`totalProfiles`、`profiles[]` 给出链进度，顶层 `currentStep`/`currentTask`/`taskResults` 始终属于当前配置；Run 的 `progress` 复用同一投影。每个完成执行的配置各自发送带配置名的通知（含跑完但判为 `failed` 的配置，其成功任务仍回写智能养成），失败配置由链汇总与 Run 错误体现；链结束后才统一执行智能养成回写。

`profile.id` 同时是 maa-cli profile 文件名（`$MAA_CONFIG_DIR/profiles/<uuid>.toml`）、账户数据目录（`data/profiles/<uuid>/`）与执行参数。`execMaaCommand` 只对 `run`、`startup`、`closedown`、`fight`、`copilot`、`ssscopilot`、`paradoxcopilot`、`roguelike`、`reclamation` 追加 `--profile <uuid>`，其余诊断/维护命令不受影响。账户级 Core 任务（`Award`/`Infrast`/`Recruit`/`Mall`/`Depot`/`OperBox`/`OperProgress`/`SwitchTheme`）没有同名 maa-cli 子命令，只能经 `run` + 动态任务执行；任务流条目缺少 `taskType` 时按 `commandId` 推导该类型，不再退化成裸命令。

设备租约与命令使用同一个 profile 解析结果：租约请求缺省 `profileId` 时同样回落到活动配置，不会退化成全局基础锁；维护类命令显式传 `deviceKey: null` 继续使用基础锁。设备作用域（租约分片、`MAA_STATE_DIR`、日志目录）解析失败时直接拒绝执行，不再静默降级到默认设备。

## 任务流模型与命令构建

任务流来自当前执行配置的 `taskFlow` 或 HTTP 请求体，入口保持 `unknown`，先经 `validateScheduledTaskFlow` 收窄为对象数组；`id`/`name`/`params` 是执行期契约字段，缺失沿用既有运行期失败。字段级校验复用 `gameTaskConfigService.ts`：Fight 的 `series`（-1~10）与临期药天数、Recruit 的许可保留/多选 Tag 策略/`force_refresh`、Infrast 的设施与换班模式、Award 的领取开关（含签到）、StartUp 的启动开关/账号/客户端类型；另校验启用且 `mode=10000` 的自定义基建排班文件与 fight 掉落目标格式。

`buildScheduledTaskCommand` 分两类：

- 带 `taskType` 的 MaaCore 动态任务生成 `run` + 序列化 `taskConfig`；Recruit 把 `skip_robot` 归一为 `preserve_tags:['支援机械']`、招募时间转数字，`force_refresh` 与 `level3_recruitment_permit_reserve` 原样保留；StartUp 把 `clientType`/`accountName` 映射为 `client_type`/`account_name`；`mode=10000` 的基建缺文件路径直接抛错，`plan_index` 缺省 0。
- 预定义命令取 `commandId` 或 `id` 首段：`startup`/`closedown` 携带客户端类型与连接地址（启动时含账号切换），`start_game_enabled=false` 时 startup 改走动态 StartUp，只连接运行中的游戏；`fight` 把多关卡折叠为 `stage1:times1,stage2:times2`，追加理智药、`--medicine-expire-days`、源石、连战倍率（负数统一用 `=` 连接）、掉落目标与企鹅物流/一图流汇报开关，旧 `expiringMedicine` 仍回退为 `--expiring-medicine`。

**客户端类型归属**：任务流启用条目里 `startup` 声明的 `clientType` 优先，其次 `closedown`；该值覆盖连接 profile 的客户端类型，供本流程其余任务共用（动态任务的 Run 顶层 `client_type`、关卡开放与活动代号判定、启动后的前台包名核验）。`fight` 的 `--client-type` 取该任务自己的 `clientType`，缺省时取流程声明的类型。流程未声明时回落到连接 profile，再回落到 `Official`。链式执行中每个配置按自己的任务流取值，不继承上一个配置，因此 B 服/海外服配置的后续任务不会以官服的 MaaCore 客户端类型运行。

`buildScheduledTaskFlowPlan` 把启用条目映射为纯数据步骤（`index`/`command`/`args`/`taskConfig`/`preActions`），执行器与确认接口共用；连接默认值由调用方解析，`getScheduledTaskFlowPlan` 仅在流程启用 `startup`/`closedown` 时解析连接。Agent `run-daily-flow` 的 dry run 返回的 `plan` 即该计划。

### 自定义基建排班

Infrast 在 `mode=10000` 时读取 `filename` 指向的 Core 排班 JSON，`plan_index` 选方案序号。服务端通过 `/api/agent/infrast-schedules` 读写该文件，只在保存时校验并原子写入，读取返回原始 JSON、不补默认值。文件根为 `maa dir config` 下的 `infrast/`，与 maa-cli 对相对 `filename` 的解析一致；绝对路径只允许落在该目录内，`..`、非 `.json` 与符号链接逃逸均拒绝。

字段语义以 MAA 基建排班协议与 Core `parse_and_set_custom_config` 为准：设施键缺失走默认换班，`[]` 表示整设施保持原样，房间无选人意图时只保持干员不动（`product`/`sort` 仍按配置处理），`skip:true` 跳过该房间；训练室用 `operatorsA`/`operatorsB`，回收站写法同制造站。校验只覆盖已知字段类型与设施/房间结构：`period` 只校验两个字符串形状，`drones.index` 接受 1–5 的整数或数字字符串，产物名只做字符串校验；未知设施键与扩展字段保存时原样保留。执行仍按 `filename`/`plan_index` 下发，`plan_index` 缺省 0。

## 步骤编排

执行器在进程内只创建一个实例，异步流程只有一个执行所有者，构造时逐个校验端口。`execute` 把整个流程包在 `withExecutionLease` 内，全程持有设备租约。

只遍历启用的任务：

- `award`：未启用任何领取项记跳过；开启图片通知时领取后截图。
- `startup`：先做连接检查，命令执行后最多重试 2 次，并以前台包名加截图双重确认游戏未闪退；关闭启动开关时经动态 StartUp 执行并沿用任务客户端类型。连接检查对自管理设备运行时的预设只记 warning，不阻断，见下文「自管理设备运行时」。
- `recruit`/`infrast`/`mall`：条件不满足记跳过；命令前打日志检查点，之后只读检查点以来的新增日志解析结论，旧任务日志不进入当前结果。
- `fight`：多关卡依次执行，每关先按客户端游戏日检查开放状态，理智耗尽后跳过剩余关卡；活动代号在下发前替换，次数是累计作战局数上限，与连战倍率同时下发；关卡次数留空或为 0 都表示不限制局数，只有正数才下发 `--times`。

步骤结论是 `success`/`failed`/`skipped`；执行被终止时进度记 `stopped`，不把取消伪装成失败。步间等待全部经 `waitForDelay`，可被停止信号中断；`stop()` 置停止标志、中止 abort controller 并取消当前延迟。流程异常退出时在 `finally` 复位执行状态，避免残留 `isRunning`。

## 进度与结果

`ScheduleExecutionStatus` 是进程级轮询投影：`isRunning`、`scheduleId`、`runId`、`currentStep`/`totalSteps`、`currentTask`、`message`、`lastResult` 与逐任务 `taskResults`。`lastResult` 是全局最近一次流程摘要，带执行时的 `profileId`；前端只在它与当前执行配置一致时展示，避免切换配置后显示上一配置的结果。逐任务条目以 `taskId` 为身份，同名任务不互相覆盖；状态 `pending`/`running`/`success`/`failed`/`skipped`/`stopped`，完成判定停止优先于失败。日常流程 Run 只有持有自己的 `schedule.runId` 时才投影步骤，未获得执行权时显示等待。

结果聚合：

- 每步产出一条 `ScheduleStepAction`：领取、公招、基建、信用收支、作战来自各自结果服务，启动/关闭/关闭前仓库与干员识别由流程直接构造。
- `parseTaskSummary` 从 stdout 解析关卡、次数、掉落、理智药/源石及公招/基建总结。
- `getFightReportResults` 按任务开关解析企鹅物流与一图流汇报结论，存在未识别掉落时判汇报失败。
- `parseFightStatistics` 把 fight 结构化回调折算为实际消耗与掉落；增量日志截断（`logComplete:false`）时只采信任务内累计的 `stats` 与 `times_finished`，逐批累加的理智与每局增量掉落不再入账，无法确认的理智字段保持缺失；截断时用完整 stdout 摘要修正局数与掉落。
- `buildFlowExecutionOutcome` 的完成消息优先级固定：停止 > 掉落汇报失败 > 任务失败 > 正常完成。
- 流程自身的 `success` 只表示「没有被停止」；`failedCount`/`errors` 只进消息与摘要。远端单条流程沿用这一历史语义，但**链式执行不据此判定配置成功**：`flowSummaryHasFailure` 按 `failedCount`、`errors`、状态为 `failed` 的动作与掉落汇报失败判定，跳过与 warning 不算；命中即把该配置结算为 `failed` 并落实 `failurePolicy`，同时仍保留完整 `FlowExecutionSummary` 与完成送信/养成回写。

## 自管理设备运行时

maa-cli 的连接预设中，`Waydroid`（Linux）与 `PlayCover`（macOS）会由 maa-cli 自己创建外部应用句柄：`open()` 在任务开始前拉起或连接外部运行时（`waydroid session start` / `waydroid adb connect`、`open -a io.playcover.PlayCover …`），`close()` 在结束时停掉它。`closedown` 任务在这两个预设下因此会停掉整个 Waydroid 会话或 PlayCover 运行时，而不只是关闭游戏客户端——这是 maa-cli 的既有行为，服务端不干预。

由此得到两条约定：

- **链里后续配置必须有自己的 `startup`**：`closedown` 之后设备不可用，只有 `startup` 能触发 `open()` 重新拉起运行时。
- **`startup` 前的 ADB 连接检查对这两个预设不成立**：会话已停时探测必然失败，而阻断会抢在 maa-cli 的 `open()` 之前判死。执行器因此只把探测结果写入 `warnings` 并继续下发命令，连通性交给 maa-cli 判定；其它预设仍保留快速失败。预设经 `connectionService` 的 `ConnectionProfile.preset` 透传到 `ScheduleConnection`，判定入口是 `isSelfManagedConnectionPreset`。

`Waydroid` 预设下 maa-cli 会忽略配置里的 `address`，改用运行时协商的地址；服务端预检读到的 `address` 因此只是配置值，不代表 maa-cli 实际连接的地址。

## cron 注册

注册表按 `scheduleId` 保存 cron 与自动更新作业，默认执行入口是 `executeScheduledTaskFromCron`。时间点归一化为去重 `HH:MM` 并生成 `分 时 * *` 表达式；日常流程按客户端服务区时区注册，自动更新固定 `Asia/Shanghai`。日常流程每个时间点回调携带 `scheduleId-序号` 触发标识，自动更新用不带序号的 `scheduleId`。

- 注册时快照任务流程与配置，之后的请求体变动不影响已登记触发。
- 重复配置同一 `scheduleId` 原子替换：任一时间点注册成功即切换到新注册并销毁旧注册；全部失败时保留上一份有效注册并返回失败。
- 部分失败：个别时间点注册失败时替换照常生效、返回成功，缺失时间点由 `times` 暴露；旧 job 销毁失败时新注册已生效，但返回 `success:false` 并附逐时间点错误。
- 已排队回调在触发时检查注册身份与 draining，重配、停止或关闭后直接丢弃；`run()` 同步调用执行入口，避免 draining 从 Run 创建与执行之间插入。
- `stopSchedule` 对未注册目标幂等；`stopAll` 只在首次调用生成摘要，销毁后拒绝新注册。`attachScheduleTriggersToLifecycle` 先挂 draining 判断再注册关闭步骤，同一 lifecycle 重复接入返回 `duplicate`，挂第二个注册表直接抛错。
- 自动更新显式禁用或缺时间点即停止并移除，无效输入不清空既有注册；作业在 MAA 执行租约内更新核心与 CLI；核心更新自带资源同步，不追加旧资源脚本。

## 设备租约与 Run

流程执行器的配置快照（`profileId`/`profileName`/完成载荷标题）随本次执行的作用域持有，只有通过并发检查并取得租约的执行才把它发布为当前流程；被设备占用、已有流程在跑或缺少配置的请求不会改写正在执行流程后续步骤的配置、日志检查点、掉落记录与养成回写。

cron 触发在执行前经 `beginAgentRun` 创建 `run_daily_flow`（计划触发为 `run_daily_chain`），`onBeforeStart` 在取得租约后、第一步之前经 `startAgentRunForExecution` 复核身份；流程结束后按实际结果结算终态，不由触发时机推断。链式执行只在整条链开始时取得一次租约，各配置的执行器调用复用同一租约上下文；链的 Run `input` 只保存 `planId`、`planRevision`、`scheduleId` 与逐配置 `profileId`/`profileName`，不重复保存完整 `taskFlow`。HTTP 入口由控制器创建 Run 并把 `runId` 传入 `executeScheduleNow` / `executePlanChainNow`；不经 Run 包装的调用方（如 Telegram）`runId` 为 `null`，以 `external` 占用出现在快照。租约被占用时流程返回 `busy:true` 与 `owner`，供 HTTP 映射 409。

## 完成通知、掉落与养成回写

执行期间每关优先按结构化回调（`StageDrops`/`FightTimes`）写掉落记录；增量日志截断时统计只采信任务内累计回调证据，并按完整 stdout 摘要修正局数与掉落，仍无法确认的理智字段保持缺失；结构化观测缺失时回退 stdout 任务总结（理智按 `times*20` 估算）；两者都无有效掉落信息时记录 `warn` 而不静默跳过。开启图片通知时领取奖励后截图。

完成载荷与 Run 元数据带 `profileId`；通知文案使用配置展示名。链式执行按配置各发一条完成通知，标题带该配置名，前端只展示一条链汇总。流程持有租约期间只把完成载荷挂到结果对象；`dispatchCompletion` 对每个结果只消费一次，在租约释放且 Run 结算落盘之后运行，先刷新智能养成关卡再发送完成通知；链式执行在整条链的租约释放、Run 落盘后逐个配置回写。副作用错误显式返回、只记日志，不改写已结算终态。cron 路径在 Run 结算后同步执行副作用；HTTP 手动路径放到 `setImmediate` 并先落盘 Run，避免通知占用租约或早于终态落库。

智能养成回写（`profileId` 取自本次完成的配置而非当前 `activeProfileId`）：

1. 读取该配置的 `profiles[profileId].taskFlow`，定位第一个带智能关卡的 fight 任务；没有则跳过。
2. 读取该配置的 `training-queue`：队列为空时移除全部智能关卡并保存。
3. 按连接 profile 的客户端类型重新生成 `current` 刷取计划；连接解析失败按默认客户端生成，不阻断回写。
4. 计划为空时按设置自动切换到下一个干员（移出已完成项并重新生成），未开启自动切换或队列只剩一项则移除智能关卡。
5. 今天没有开放关卡时移除智能关卡；否则用开放的智能关卡替换，保留 `pinned` 与普通关卡。
6. 回写后按最新配置重建引用该配置的计划链快照并重注册 cron；注册失败只记录，不改写已保存的流程。

回写只重新生成自己的计划，不消费客户端待应用的计划；客户端 apply 因游戏日/客户端类型/关卡关闭被拒绝时，不影响已注册 cron 与已有 Run。重建时计划 `openStages` 存在（含空数组）即为权威，只有缺失时才回退到 `stages` 中未标记关闭的条目。写回条目为 `{stage, times, smart:true, trainingOperators}`。

## 重启恢复

运行时初始化在读取持久配置前先把触发源注册表接入生命周期，保证恢复失败时关闭流程仍能停止之后注册的 cron。恢复先读执行配置文档：`schedule.enabled` 的计划按已保存时间点、`profileIds` 顺序与各配置 `taskFlow` 重建链式快照后重新注册，客户端类型取 `timezoneProfileId`（缺省取计划首个配置）的连接；没有计划时回退到旧 `automation-tasks.schedule`。自动更新同理。恢复只注册触发源、不执行流程；重启时残留的链 Run 由 Run 存储恢复转为 `interrupted`，不会续跑剩余配置。
