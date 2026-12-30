# 养成

本域维护养成队列、设置、计划预览与应用、智能养成关卡同步与刷新、材料展示与队列命令所有权。

## 页面与数据

- 队列、候选干员、材料面板、刷图计划与设置面板消费 `training` 领域 Query/命令；当前 profile 来自 `execution-profiles`。队列与设置保存在服务端 `settings.training` 文档（按 profileId 分桶，队列 revision 由成员与 elite 目标计算，不含设置）；不落本地 JSON，也不读写 TOML。
- 服务端接口：`GET /api/training/operators`、`GET/PUT /api/training/queue`、`POST /api/training/sync`、`POST /api/training/plan`、`POST /api/training/apply`。`GET /api/training/queue` 返回 `{queue,settings,revision,lastUpdated,gameDate,clientType,flowSync}`；`flowSync` 根据 profile taskFlow 中是否仍存在绑定的作战任务及同步错误真实计算为 `synced`/`not_applied`/`failed`，绑定任务被移除时返回失败与原因。
- `PUT /api/training/queue` 支持 `queue`/`settings`/`revision` 部分更新，revision 冲突返回 `training.revision_conflict`；写入队列后服务端按当前绑定或含 `smart` 关卡的作战任务自动同步智能关卡，同步失败保留已写入队列并在训练文档记录真实 `flowSync` 错误（`PUT` 仍返回更新后的队列快照）。`POST /api/training/sync` 执行同一条同步链路并返回同步结果，不伪装成只读读取。
- 应用计划校验 queue revision、游戏日、客户端类型与当前开放关卡（资源收集全开放活动期间资源本视为开放）；失败返回 409 `training.plan_stale`，`details` 包含 `reason`（`game_day`/`client_type`/`stage_closed`/`queue_revision`）；除 `queue_revision` 外还包含 `gameDate`/`planGameDate`、`clientType`/`planClientType` 与 `closedStages`，`queue_revision` 仅返回 `reason`。

## 队列命令

- 队列命令 owner 串行化所有 `add`/`remove`/`undo`/`reorder` 写入，基于最新权威快照构造完整 `PUT /api/training/queue` 队列（不依赖服务端单条增删接口），revision 冲突按失败结果返回，不自动重读重试；写成功后写入 Query 缓存并发布 `training-queue`/`materials`/`training-plan` 失效，写后刷新失败带 `uncertain` 提示。命令与 pending 在 Activity 隐藏/页面重载后继续由模块级 owner 裁决。
- 候选列表由 `GET /api/training/operators` 返回，带 `recognition`（`complete`/`partial`/`missing`）汇总；非完整识别时未确认干员显示未知且不可加入（partial 快照中 `own=false` 同样保持未知），缺失材料数据时禁用并给出原因。全部目录补行复用 `game-data` 的干员目录与 OperBox 快照。

## 计划与应用

- 计划生成 `POST /api/training/plan`（`mode=current|all`）返回 `openStages`/`closedStages`、材料层级、理智与预计时间；队列为空或数据缺失返回明确错误。计划在客户端冻结队列 revision、设置 revision、游戏日与客户端类型，任一项变化即作废旧计划需重新预览。
- 应用 `POST /api/training/apply` 在写前完成计划上下文、开放关卡、设置类型与 profile taskFlow 校验，并清理旧 `training-` 训练步骤及旧 Node 迁移出的 `baseID#N` 拆分作战关卡，再按 `pinned + 智能养成 + 普通` 顺序写入目标 profile 的单个作战任务的 `params.stages`（没有合适作战任务时创建），保留普通/置顶关卡与未知字段；`smart` 关卡携带 `trainingOperators`，旧拆分组中无标记的绑定训练关卡按旧训练步骤替换。应用同时保存设置与 `trainingFlow` 绑定并清除 `flowSyncError`；profile taskFlow 与设置文档在同一事务提交（存储不支持事务时失败回滚），失败返回真实 HTTP 错误而不是 200 部分成功。`settings.useMedicine`/`useStone` 写入作战任务参数的 `medicine`/`stone`（含 0 值），`medicine_expire_days=0`，保留已有 `series`；队列非空且设置包含 `fallbackStage` 时追加同形状的智能 fallback 关卡。
- 显式应用在已写入后对引用该 profile 的已启用定时计划执行 cron 对账并返回 `scheduleSync`（`attempted`/`success`/`message`）；自动队列同步不触发计划定时对账。应用成功后发布自动化配置/计划作用域失效并刷新队列；部分成功/刷新失败保留已应用结果并显示重试入口；应用失败清空计划并提示重新预览。
- 计划/流程/智能养成 Run 成功结束后刷新每个成功 profile 的智能关卡：读取当前队列与计划；队列为空移除智能关卡，目标材料已齐且 `autoSwitch` 开启且队列有多位干员时推进队列首位并重新生成计划，否则按当前开放关卡重写智能关卡并刷新 `trainingOperators`/资源消耗参数；刷新保留置顶与普通关卡。队列变化后的自动同步只改写已绑定的智能关卡，不推进队列。
- 设置修改通过队列 PUT 写入当前 profile，`autoSwitch`/`notifyOnComplete`/`useMedicine`/`useStone` 字段校验由服务端完成；隐藏字段保留，旧 `notify` 别名仅在缺少布尔 `notifyOnComplete` 时迁移。`notifyOnComplete` 当前仅保存设置，不触发通知。

## 验证边界

队列/计划/应用/同步可在真实服务与浏览器中核对；材料与掉落计算依赖挂载的参考数据，真实设备识别快照影响候选拥有状态；真实 Run 完成后的智能关卡刷新与自动切换需可成功结算的 Run（零步骤或真实 Core 链路）。未配置参考数据时页面应显示空/警告，不得判为代码失败。
