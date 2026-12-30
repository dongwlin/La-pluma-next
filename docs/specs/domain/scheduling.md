# 日常流程与定时触发

本域拥有任务流模型、计划编译/执行、cron 调度、每日/每周标记与配置 owner 边界；HTTP 字段见 [HTTP API](../../api/http.md)，Run 终态语义见[执行身份与生命周期](../../architecture/execution.md)。

## 所有者与数据

- 前端 `execution-profiles` 持有当前 profile、profile 列表、计划列表与执行；`automation` 通过适配器把任务流编辑结果保存到当前 profile 的 `taskFlow`（适配器把旧 `commandId`/字段映射为 Go 任务类型与参数，保留 Fight `stages` 中的 `smart`/`pinned`/`trainingOperators` 标记、参数 camelCase 归一）。`useAutomationExecution` 提交时调用计划/任务流执行路径，不直接向 Core 传 CLI 命令字符串。
- 服务端 profile 与 plan 存 SQLite：`profiles`（connection JSON、instanceOptions、taskFlow JSON、active 唯一）、`plans`、`plan_profiles`（有序 profileIds）、`plan_schedules`。非 UUID 的旧 MAA profile 只经导入接口成为 UUID profile；运行期不读写 TOML。`/config/automation` 文档只保留旧任务流/UI 状态，`activeProfileId` 由 profiles.active 管理并拒绝直接写入。
- 任务流条目字段：`id`、`name`、`type`、`params`、`enabled`、`required`、`daysOfWeek`、`dailyOnce`；`UserDataUpdate`/`DepotMaintain` 是伪任务：`UserDataUpdate` 在计划/任务流编译时展开，`DepotMaintain` 编译为动态步骤并在运行期按缺料展开 Fight。`Fight` 任务可带 `params.stages` 数组（字符串或含 `stage`/`times`/`smart`/`pinned`/`trainingOperators` 的对象）；计划编译把每个有效关卡展开为独立 Fight Step，Step 快照/计划投影保留 `smart`/`pinned`/`trainingOperators` 标记但不传给 Core 参数；`stages` 为空表示不产生 Fight Step。旧 Node 迁移的 `baseID#N` 拆分与 `training-` 旧步骤在训练应用/同步时折叠或替换。

## 计划编译与执行

- `POST /api/plans/{planId}/execute` 创建单一 `run_daily_chain` Run，要求幂等键；服务端按 `profileIds` 顺序读取各 profile 的 taskFlow 并编译为 Step 快照（`plan_compile.go`），跳过 disabled 条目；`daysOfWeek` 与每日/每周标记按每个 profile 自己 connection 的 `clientType` 游戏日（04:00 边界）计算，`dailyOnce` 与 `UserDataUpdate` 的 `everyTime/daily/weekly` 读取内部 `daily_task_marks`（保留最近 35 个游戏日）。`taskFlow` 中启用 `StartUp`（优先）或 `CloseDown` 声明的显式 `client_type` 传播给同一流程后续任务，显式任务参数 `client_type` 不被覆盖。
- `POST /api/profiles/{profileId}/execute` 以 `run_daily_flow` 执行单个 profile 当前 taskFlow 的独立 Run，不创建或引用计划，也不产生 `planId`/`profiles[]` 链进度；复用同一 taskFlow 编译逻辑（周计划、每日一次、伪任务与 Fight 多关卡标记），要求幂等键，编译出资源消耗步骤时同样只允许 admin token 并写审计日志。
- `UserDataUpdate` 展开为 `OperBox`/`Depot` Step（`triggerInterval` 到期才执行，否则生成 `skipped` + 原因）；`DepotMaintain` 在运行期由 `depot_maintain*` 实现先刷新仓库、再按材料缺口追加 Fight Step（活动/资源收集全开、库存足够、无效计划等情况跳过并记 warning）。运行时动态展开生成的 Fight 若包含 `medicine`/`stone`，需要 admin token 与显式 `allowResourceConsumption:true`（否则 Run 以 `validation.resource_consumption_required`/`auth.forbidden` 失败并记日志），授权成功写结构化审计日志；展开失败使步骤与 Run 显式失败，空展开记录 `no_plan`/`inventory_enough` 原因。
- 所有 step 参数经 `domain/task` 校验/规范化；Fight 多关卡与智能标记在编译前保留于 taskFlow，展开后的每 Step 只含单关 Core 参数（`medicine`/`stone`/`series` 等来自训练设置）。`Infrast` `mode=10000` 的排班 JSON 通过 `GET/PUT /api/infrast/schedules/{name}` 读写 `MAA_CONFIG_DIR/infrast/`，路径限制与符号链接逃逸拒绝。
- 链执行按 profile 串行，整个 Run 以首个 profile 连接派生的 `deviceKey` 占用设备并在创建时检查一次；`failurePolicy=stop` 首败停止，`continue` 记录失败并继续后续步骤，用户停止后剩余 profile 保持 `pending` 不启动。`progress.planId/currentProfileIndex/totalProfiles/profiles[]` 与终态 `result.summary.profiles[]` 保留逐 profile 结果与摘要；每步成功事实只以 Run 终态与结果为准。`PUT /api/plans/{planId}` 区分字段省略与显式 `timezoneProfileId:null`（清除旧值），计划主体与 schedule 单事务更新。
- Run 终态落盘后，Run 服务调用完成钩子；训练域对成功结算的 profile 刷新智能养成关卡（队列目标、`autoSwitch` 推进、队列空清理），失败只记录日志不改写 Run 终态。队列写入自动同步只改写已绑定任务的智能关卡，不推进队列也不对账 cron；显式训练应用会对引用该 profile 的已启用计划对账 `scheduleSync`。Run 终态通知由 RunService 在终态落盘后异步派发，见下节；训练 `notifyOnComplete` 当前仅保存设置，不触发通知。

## Cron 调度

- `usecase.Scheduler` 用 `robfig/cron/v3` 按 plan 的 `timezoneProfileId`（缺省 `profileIds[0]`）的 clientType 时区注册 `times` 的 `CRON_TZ=` 任务，`pausedTimes` 不注册；设备对账前不启动时钟，触发前再次检查准入，未就绪记日志跳过。注册/对账在启动、profile/plan 变更和删除时执行，`pausedTimes`/`times` 校验 `HH:mm` 并去重；注册失败写 `last_error`，不自动补跑。
- 每次触发用 `cron:<slot>` 幂等键（slot 为时区时间 `YYYY-MM-DDTHH:mm`），同 slot 已完成/在途不重复启动；触发失败只记日志与 schedule 日志。`PUT /api/plans/{planId}/schedule` 保存定时并触发对账；调度触发时重新读取 profile taskFlow 编译，不持有旧任务流快照。
- 旧 `execution-profiles`/`automation-tasks` 关系：服务端重启后由 `plans` 行重建调度，不依赖前端页面挂载；关闭页面不影响定时注册与运行。

## 结果与通知

- 模板/结果摘要归 Run 层：`result.summary` 含计数、`actions`、`errors`、`taskResults` 与链 profile 摘要；错误的步骤失败不会因 HTTP 或页面状态被当成成功。
- Run 终态持久化成功后由 RunService 通过 `NotificationService.Send` 异步通知已启用的出站渠道（Feishu/Telegram，顶层与渠道开关同时启用）；成功/失败/中断会发送，用户停止（`stopped`）不发送，终态按 Run ID 去重一次。`run_daily_chain`/计划终态使用 `result.summary` 的 `planName`/`profiles[]` 生成链摘要，包含各 profile 结果与失败信息；定时与手动触发共用同一终态通知，不重复发送。调度触发失败只写日志/`lastError`。手动/定时/队列同步与自动 Run 完成后的智能关卡回写见[养成](training.md)，训练 `notifyOnComplete` 仅保存设置未触发通知。

## 验证边界

计划编译、跨日/周计划跳过、链失败策略、cron 注册与设备占用需在真实服务+数据库核对；真实设备执行还需 Core/ADB。临时脚本结论只用于当次交付说明，不提交回归套件。
