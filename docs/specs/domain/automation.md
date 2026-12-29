# 自动化

本域拥有日常任务流页面、任务编辑、计划/定时展示、执行摘要与通知配置；任务流的后端编译与 cron 归[日常流程与定时触发](scheduling.md)。

## 页面与任务流

- 页面由 `AutomationWorkspace` 组合任务流、任务编辑、设备画面、执行与计划卡；配置草稿经 `user-config` 单一通道保存到当前 profile 的 `taskFlow`（适配器编码为服务端 TaskFlow 形状，保存 `enabled`/`required`/`daysOfWeek`/`dailyOnce`）。`execution-profiles` wire 适配把 `Fight.params.stages` 原样保留为 `stage`/`times`/`smart`/`pinned`/`trainingOperators` 数组，不再把多关卡拆成独立任务或丢弃标记；旧 `baseID#N` 拆分条目读取时折叠为同一任务的 stages。
- 任务类型：StartUp、CloseDown、Fight、Infrast、Recruit、Mall、Award、OperProgress、SwitchTheme、Copilot/SSSCopilot/ParadoxCopilot、Depot、OperBox、Roguelike、Reclamation，以及伪任务 `UserDataUpdate`（数据更新：OperBox/Depot 与 everyTime/daily/weekly）与 `DepotMaintain`（库存保持：按缺料动态展开 Fight）。任务目录、默认值、字段渲染与校验为纯模型；`required` 控制失败策略，周计划开关按周一至周日切换，`dailyOnce` 每日一次在服务端按游戏日跳过。
- 排序只允许启用项拖拽（10px 激活阈值、指针取消/恢复、关闭游戏置底），不改不可见字段；任务流为空时编辑器保留空白行；删除/插入/改名经模型返回新数组才保存。同类型任务可添加多条并逐个重命名，名称空值（含纯空白）回退任务类型默认名，流程行、名称模态窗内的任务名称输入与提交步骤名使用解析后的名称，任务配置面板标题固定为“任务配置”；任务名称、每周执行日、每日仅执行一次与必要任务（失败停止流程）分别收进标题栏右侧菜单的“修改名称”“重复设置”“失败策略”模态窗。Fight 关卡编辑支持置顶、普通关卡与智能养成关卡；智能养成从当前 profile 队列生成计划并插入 `smart` 行；次数留空=不限局数；公招时长失焦归一为 60–540 并取 10 倍数。计划/运行成功后的智能关卡动态刷新、队列自动同步与自动切换归[养成](training.md)。
- 任务配置面板按字段类型渲染（文本/数字/开关/选择/干员/列表/排班文件/掉落目标/养成计划列表等），未知字段保留；`Infrast` `mode=10000` 通过 `GET/PUT /api/infrast/schedules/{name}` 选择/新建排班文件，文件名改动后须加载或新建才可保存；编辑器只映射房间三态（更换/保持/跳过），未建模字段原样保留。列表字段按逗号/顿号/分号/空白切分并校验；`Fight.drops` 解析 `物品ID=数量` 目标。

## 执行、定时与摘要

- `useAutomationExecution` 提交当前任务流执行：通过 `execution-profiles` 的 `executeProfileTaskFlow` 把任务流保存到当前 profile，然后调用配置任务流执行端点创建独立的 `run_daily_flow` Run（服务端仍负责周计划/每日一次/伪任务与 Fight 多关卡编译），不查找、创建或执行单 profile 计划；manual/其他入口仍经 `submitRunSteps` 提交 Step 列表。提交使用稳定幂等键防重复；活动 Run 身份由 `task-execution` 控制器持有，页面刷新/隐藏只恢复观察，不把 HTTP 返回或页面卸载当终态。
- 计划卡显示 profile 对应的计划与定时（`GET /api/plans`、`PUT /api/plans/{id}/schedule`），活动状态来自 `GET /api/runs?state=active|terminal` 投影与 `task-execution` 快照；计划卡只展示 `run_daily_chain` 计划执行，手动 `run_daily_flow` 运行不产生链进度、不改变计划运行状态；计划执行卡展示链 `profiles[]` 进度与终态 summary。调度触发与 cron 注册失败写 `lastError`，由计划/调度 API 读取；页面不直接注册 cron。
- 执行结果卡按 Run 终态/step 结果生成 activities、errors、taskResults 与摘要；失败/跳过/停止分开计数，警告不当作失败；流程逐项状态按 taskId 关联任务实例，旧摘要缺少 taskId 时按名称回退且不猜测重名结果；Run 终态是唯一完成信号。Run 终态成功/失败/中断由服务端按已启用通知渠道自动发送（停止不发送，计划链使用链摘要，终态去重一次），页面结果卡独立展示，不修改 Run 记录。
- 通知配置页（`NotificationSettings`）读写 `/api/notifications`：渠道顺序固定 Feishu（`appId`/`appSecret`/`chatId` 或 `openId`/`msgType`/开关）在前、Telegram（`botToken`/`chatId`/开关）在后，通过 `user-config` 协调器自动保存完整配置（开关与选择立即提交，文本输入 300ms 去抖并在失焦/页面隐藏时冲刷），无手动保存按钮与保存状态，卡片不保留启用顺序说明；保存失败 toast 提供重试入口，保存成功静默，加载失败 toast 提供重新加载入口。可对单渠道发送测试消息；未知扩展字段保留，凭据只存服务端且不日志回显。顶层与渠道开关同时启用时，Run 终态与计划链摘要自动发送通知；用户停止不发送，测试按钮仍可验证渠道配置。

## 活动与基建排班

- 活动卡读取 `GET /api/data/activity?profileId=`，显示服务端获取并缓存（本地文件可覆盖）的 `StageActivityV2.json` 活动/资源收集窗口/失败原因；刷新失败时保留旧缓存或显示不可用，不伪造活动；不展示活动作业完成进度。
- 基建排班文件读写见上；`GET /api/infrast/schedules` 列表返回文件名/大小（文件真实 stat 字节数）/修改时间/有效性；保存时服务端校验并原子写入，路径限制在 `MAA_CONFIG_DIR/infrast/` 内，`infrast` 目录本身的 realpath 也必须位于 MAA 配置目录内，拒绝 `..`、非 `.json` 与符号链接逃逸。

## 验证边界

任务流保存/计划编译/执行/结果展示可在浏览器与服务核对；周计划/每日一次跳过需跨游戏日或服务端日志核对；真实任务执行、掉落与通知发送需 Core/设备与外部凭据，临时脚本不替代。
