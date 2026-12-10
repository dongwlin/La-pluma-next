# 自动化

本域拥有自动化页的流程编辑、排序、定时、执行摘要、通知卡与自定义基建排班编辑；本域只保留局部交互状态，不建第二份配置、保存队列或运行状态机。

## 页面、流程与执行摘要

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳与工作区 | `pages/automation/AutomationTasks.tsx`、`AutomationWorkspace` | 页面只组合；工作区持有配置/Run 订阅、选中项、删除撤销、连接测试、失效、排序与加载门控 |
| 流程列表与页脚 | `AutomationTaskFlowPanel` | 只读 Run 投影与配置回调；页脚空闲只有“开始”，提交中“正在启动”，运行中只“终止”，停止中“正在终止” |
| 执行结果 | `AutomationRunOutcomeCard`（含 `AutomationExecutionSummary`） | 独立卡片，排在任务流程下方；同一张卡里放“最近执行”摘要与链进度，数据仍来自工作区只读 Run 投影 |
| 任务编辑 | `AutomationTaskEditor`、`AutomationTaskField` | 只接收显式 props，不读取配置通道或执行控制器；命令专属高级设置与 startup 连接测试各自独立 |
| 定时编辑 | `AutomationScheduleCard` | 绑定 `model/automationSchedule.ts`，结果经 `onChange` 交给唯一配置 owner |
| 通知配置 | `NotificationSettings` + `automation/notification-config` Query | 独立卡片；保存成功用 `setQueryData` 回写同一 key，不保留模块级副本 |
| 排序接线 | `useListSorting` | 任务流程与运行计划「配置队列」共用的预览、pointer 生命周期、Escape 与公告；规则来自 `model/listSort.ts` |
| 纯模型 | `model/activity.ts`、`flowExecution.ts`、`automationSchedule.ts`、`taskFlowCommands.ts`、`taskFlowSort.ts`、`listSort.ts`、`stageEditing.ts`、`dropTargets.ts`、`infrastScheduleEditing.ts` | 不访问 React、网络或存储 |

状态边界：

- 配置写入单通道：流程、定时与任务编辑都调用工作区 `updateConfig`，不创建草稿副本。
- 读取完成前只读：`loadState` 为 `idle`/`loading` 显示固定高度占位，`failed` 显示错误与“重新加载”（`reload({force:true})`）；只有 `ready` 进入编辑。保存失败不回退为只读，草稿仍可编辑，并以固定 id 的 error toast 提供“重新同步”。
- 提交期间锁定：`isSubmitting || isRunning` 时排序、增删、启用、撤销、任务选择、参数编辑与挑选器全部禁用；定时卡与通知卡是独立保存单元，不受流程锁影响。
- 执行只读：页脚与摘要只消费 `isRunning`/`isStopping`/`isSubmitting`/`taskResults`/`currentStep`/终态摘要。运行期不推进度 toast；固定 id `execution` 只用于提交失败、终止失败与终态提示。运行或提交期间删除按钮淡出并保留占位；点击开始后焦点移交“终止”，接管已有 run 时不抢焦点。停止请求成功但 15s 内看不到 `stopping`/终态时解锁按钮允许重试；等待战斗结束态不算停止确认，不触发该超时。
- 归属按操作标识判定：本页发起或概览快捷入口发起的同一 `run_daily_flow` 都能看到进度并停止；cron/Telegram 发起的流程不成为本页执行。
- 摘要不推断完成：步间延迟时 run 仍活动，只有服务端终态摘要或 `schedule.lastResult` 投影进入“最近执行”。

任务参数默认值与迁移（`model/automationTaskDefaults.ts` 定义，`automationConfig.migrateTaskParams` 在读取旧草稿时补齐）：

| 任务 | 规则 |
| --- | --- |
| Fight | 临期药使用 `medicineExpireDays`（0 禁用）；旧 `expiringMedicine`（瓶数）迁移为“两天内过期”固定窗口（旧 0 保持 0）后删除旧键，新字段存在时优先。`series` 下拉 -1~10，旧资源只接受 -1~6；`-1` 以 `--series=-1` 单 token 下发 |
| Recruit | `level3_recruitment_permit_reserve`（0 表示不保留）；`force_refresh` 保留，迁移只补默认值；次数 0 或不选确认星级表示只计算 Tags |
| Award | `signinevent`（限时签到活动奖励） |
| Infrast | 设施补充 `Recycle` 与 `AssistantChange`，默认集合不变 |
| StartUp | `start_game_enabled` 默认 `true`；关闭时日常流程走 MaaCore StartUp 动态任务，只连接运行中的游戏；`accountName` 迁移保持原值 |

服务端 `gameTaskConfigService.ts` 维护同一组限制，日常流程构建与 Agent `run_task` 共用；前端 `findTaskFlowValidationFailure` 在提交前给出同样的范围提示。`TaskParams` 只声明本页已知参数，`TaskParamKey`/`TaskParamValue` 是字段键与写回值的派生类型；流程项形状由 `TaskFlowWireItem` 描述，wire 字段与序列化顺序不变。

### 排序

模型规则：欧氏距离 `>=10px` 才激活；目标索引先移除被拖拽项，再按其余项中线计算；同位置、越界或缺失源项返回原数组引用；合法移动保持长度与成员多重集合；`placeClosedownLast` 把 `closedown` 稳定移到末尾；键盘上下与拖拽共用同一移动函数，无效移动必须返回原引用。

React 接线：`pointerdown` 记录起点并尽量 `setPointerCapture`；`pointermove` 超阈值后只更新本地预览；`pointerup` 把最终顺序经 `onCommit` 交给配置 owner 一次写入；`Escape`、`pointercancel`、Activity 隐藏/卸载取消并恢复原顺序；方向键共用同一模型，提交后写入 `aria-live` 公告。

`pointermove`/`pointerup`/`pointercancel` 挂在 `document`，排序不依赖 capture 是否仍属于手柄；`lostpointercapture` 不取消排序（浏览器可能在重排后释放 capture），capture 只用于指针离开手柄时的浏览器语义。

运行计划的「配置队列」复用同一接线：已加入的配置按 `profileIds` 顺序排成可拖拽行（手柄 + 参与开关），未加入的配置列在后面且手柄隐藏；写入是异步往返，拖拽提交后到响应返回前用待确认顺序覆盖展示，避免列表先回弹到旧顺序。关闭末尾行的开关只表示移出计划，从末尾追加，不保留原位置。

本页运行该计划的链 Run 期间，队列行就地表示进度：左侧手柄换成链状态图标（形状与颜色承载状态，文字状态只留给辅助技术），右侧参与开关保留展示但不可用，当前配置行用主色强调配置名；未参与的配置整行保持灰态、手柄位置显示空心圈。拖拽排序与开关写入随运行一起锁定。

计划卡页脚只有一个操作位：本页正在观察该计划的链 Run 时显示「终止」（终止确认中为「正在终止」），提交流程在途时显示「正在启动」，其余状态显示「开始」。三种状态互斥，切换依据来自只读 Run 投影与本页提交状态，不由点击时机推断。链进度不留在计划卡内，见下方执行结果卡。

### 定时

`AutomationScheduleCard` 把 `{enabled?, entries?}` 交给工作区 `updateSchedule`，由后者合并、规范化并写入唯一草稿。

| 操作 | 规则 |
| --- | --- |
| 新增 | 从 12:00 起找第一个空闲整点；24 个整点占满返回 `null`，提示“没有可添加的执行时间” |
| 编辑 | 单个 `HH:MM` 文本字段，失焦归一化；非法提示“请输入 00:00–23:59 的时间”并回退，重复提示“该执行时间已经存在” |
| 删除/启用 | 返回新数组；未知索引无可见变化 |
| 上限 | `MAX_SCHEDULE_ENTRIES=6` 时禁用新增并提示；模型不裁剪已有行 |
| 关闭态 | 不渲染编辑行，显示“已暂停 + 时间摘要” |
| 展示 | 运行计划卡把每个执行时间渲染为并排芯片（时间 + 启用开关 + 删除），末尾是虚线“新增”按钮；芯片换行而不横向滚动 |

执行期间开关、时间字段、增删与启用项全部禁用；禁用事实来自只读 Run 投影。卡片自动保存，无保存按钮。执行时间按连接 profile 的客户端服务区时区注册 cron（国服/繁中 `Asia/Shanghai`，其它服各自时区），非国服触发的绝对时刻与浏览器本地时间不同；游戏日刷新时刻不在计划卡内重复标注。执行前关卡开放检查与总览、养成计划共用同一游戏日判定；资源收集全开放期间不因周表未开放跳过资源本。

纯模型补充：`parseScheduleTime` 非法回退 `00:00`、越界夹到 `23:59`；`normalizeScheduleEntries` 丢弃非法与重复项，`enabled` 缺省 `true`；旧 `times` 经 `scheduleEntriesFromTimes` 转为全启用 entries，`activeScheduleTimes` 只导出启用项；`createDefaultScheduleEntries` 每次返回新的 `08:00/14:00/20:00`；`setScheduleTimeEntry` 返回 `invalid`/`duplicate`/`missing` 且不修改草稿。

### 执行结果卡

`AutomationRunOutcomeCard` 是任务流程列里的第二张卡片，位于 `AutomationTaskFlowPanel` 之后。它承载「最近执行」摘要与链终态进度：活动链的逐配置进度改由计划卡的配置队列就地表示，结果卡只在链结束后渲染每个配置的计数与失败原因。只有链终态、没有摘要时只渲染链进度；两者都为空时整张卡不渲染。`AutomationExecutionSummary` 以 `divider={false}` 嵌入，避免与外层卡片重复顶部分隔线。

链终态每行只显示状态图标与配置名：图标形状与颜色承载状态，文字状态保留为仅供辅助技术的标签。结果卡按内容展开，不设内部滚动。

### 执行摘要

`AutomationExecutionSummary` 只接收工作区选好的 `displaySummary` 与 `runId`：

- 摘要为 `null`（如新提交在途）时继续显示上一份；相同 `runId` + 相同内容不重置手动收起；新 `runId` 到达时即使内容相同也重新决定是否展开；失败（`failedCount`/`errors`/失败动作/失败上报）自动展开。
- 标题行右侧只显示“用时 N 秒”，不显示成功/失败/跳过计数与状态图标；失败、跳过与未确认结果由摘要文案和展开详情表达。
- 游戏任务动作在汇总行下按干员展开 `details`（培养结果与原因）与 `deferredMastery`（本轮未执行的专精目标，标为待处理，不计失败）；专精条目 `Completed` 显示为已启动训练，只有不带专精等级的 `Completed` 才显示已完成。
- 展开明细隐藏启动/关闭成功通知与无明细的常规收尾成功；失败、跳过、未确认、逐项领取、识别数量、关卡掉落与干员明细保留。过滤只作用于展开列表，摘要行格式化与失败判定仍用原始动作；过滤后无内容时不显示展开按钮。
- `selectFlowDisplaySummary` 优先级：本页持有 run 的终态摘要 → 空闲时服务端 `schedule.lastResult` → 不展示；运行中或提交在途不展示旧摘要。

### 通知配置

`NotificationSettings` 使用 `notificationConfigQueryOptions()` 读取 `automation/notification-config`（全局默认新鲜期、`retry:false`）。保存调用 `saveNotificationConfig`，成功后把提交快照 `setQueryData` 回写同一 key；保存请求不绑定页面 `AbortSignal`，页面隐藏/卸载不取消已发出保存，迟到响应按请求序号裁决。测试通知是独立命令，只中止自己的测试请求。

卡内状态：加载中只显示固定高度“读取通知配置…”；加载失败显示固定高度错误并提供“重新加载”，错误详情走固定 id 的 error toast；总开关关闭时渠道输入与测试禁用；总开关开但无可用渠道/凭据时提示不会发送；编辑后才可保存，成功后回到“已保存”并再次禁用，失败保留草稿与脏态；测试与保存互不禁用，结果走各自固定 id 的 toast。

### Activity

Activity 隐藏清理排序的 document 监听并丢弃预览，保留摘要展开状态、选中项与配置通道；真正卸载重置选中、预览、摘要与连接反馈，删除撤销 toast 由全局通知器持有。配置草稿、pending 队列与 Run 身份仍由应用级所有者持有。

## 纯模型与排序

### 任务流程命令

| 规则 | 行为 |
| --- | --- |
| 命令身份 | `resolveTaskCommandId` 优先 `commandId`，缺失时回退 id 前缀；执行校验使用该结果 |
| 添加任务 | 复制定义 `defaultParams` 生成新 `params`，id 为 `${commandId}-${now}`；剥离 `icon`/`paramFields`，保留其余持久化字段 |
| 关闭游戏 | 新关闭游戏任务继承启动游戏的 `clientType`（缺省 `Official`），始终追加到末尾；添加其它任务会重新经过 `placeClosedownLast` |
| 恢复删除 | `insertTaskFlowItem` 按删除索引插入，越界夹取到 `[0, flow.length]`，再保证关闭游戏在最后 |
| 删除/启用 | 返回新数组，未知索引无可见变化 |
| 参数编辑 | `updateTaskFlowParams` 只替换目标任务；`clientType` 变化时同步启动/关闭游戏步骤 |
| 关卡分组 | `splitStagesForEditing` 输出 置顶 → 智能养成 → 普通 → 空白；`orderStagesForEditing` 按同序拼接；组内保持原顺序，每项只归类一次；同时带 `pinned` 与 `smart` 的异常形状只归入置顶 |
| 执行前校验 | 先检查启用中的自定义换班（`Infrast`、`mode=10000`、`filename` 为空），再检查 `fight` 掉落目标；返回第一个无效任务 id 与提示，工作区发送全局通知并选中该任务 |

### 掉落目标

`fight.params.drops` 支持文本 `30011=10,30062=5` 与旧对象 `{ "30011": 10 }` 两种形状。物品 ID 只允许字母、数字、`_`、`-`；数量必须是正整数，`0`、负数、小数与非数字使整份输入无效；任一条目非法时 `parseDropTargets` 返回 `null`，执行前校验据此阻止提交；空值解析为空数组；重复条目保留原顺序；`formatDropTargets` 输出无空格规范文本。

## 任务编辑

### 关卡编辑与智能养成

`model/stageEditing.ts` 输入 `Array<string | StageConfig>`，输出新数组或原引用：

| 规则 | 行为 |
| --- | --- |
| 默认列表 | 草稿缺失返回新的空白行；显式空数组保持为空 |
| 分组 | 置顶 → 智能养成 → 普通 → 空白；异常双标记只归置顶 |
| 养成干员 | `findTrainingOperators` 取最后一个带干员信息的智能关卡 |
| 置顶 | 字符串行升级为 `{stage, times:'', pinned:true}`；对象行切换 `pinned`；智能关卡与缺失索引返回原引用 |
| 改名/次数 | 字符串行升级为对象；缺失索引返回原引用；次数以 `times` 数值或 0 起算，最低 0，非正数归一化为空表示不限制局数，智能关卡不参与 |
| 删除 | 删空后保留一个空白行 |
| 智能养成移除 | 保留置顶与普通关卡（空白行丢弃），无剩余时回退空白行 |
| 智能养成插入 | 置顶之后、普通之前插入生成项，再经 `orderStagesForEditing` 统一顺序；沿用计划的 `stage`/`totalTimes`，写 `smart:true` 与本次干员名列表 |

`AutomationStageEditor` 只在模型返回新数组时 `onUpdate`；无效索引与智能关卡的不可达编辑不写配置。插入智能关卡前读取当前 `profileId` 的养成队列并生成该配置的计划，不回退旧全局 `training-queue`。智能养成失败文案：队列为空/读取失败“智能养成队列为空，请先添加干员”；生成失败“生成刷取计划失败”；无关卡“当前干员材料已集齐！”且不写回；抛错“操作失败: …”；`finally` 始终清在途标记。公招时长失焦归一化为 `Math.round(value/10)*10` 后夹取 60–540，非有限输入回退 540。

### 挑选面板

触发器是只有 `+` 图标的共享 `Button`，可访问名称“添加任务”；菜单 `role="menu"`、`aria-label="可添加任务"`，各项 `role="menuitem"`。Base UI DropdownMenu 接管方向键、Home/End、Escape 与焦点归还；外部按下在菜单及触发器之外关闭。选择后由页面加入流程并选中新任务；运行态 `disabled` 时收起菜单。菜单项显示当前流程中同 `commandId` 的数量（含拖拽预览顺序）；弹层为非模态、portal 定位、不锁页面滚动、使用不透明 `bg-popover` 表面。

### 自定义基建排班编辑

Infrast 任务在 `mode=10000` 时以 `filename`/`plan_index` 选择 Core 换班方案；编辑器不把排班表写进任务参数，而是通过 `/agent/infrast-schedules` 读写 `<maa config>/infrast/` 下的 JSON，路径规则与 maa-cli 解析 `filename` 一致。设施缺失、`[]`、保持干员、`product`/`sort`、`skip`、训练室 A/B、回收站与未知字段的 Core 语义由[日常流程与定时触发](scheduling.md#自定义基建排班)维护；编辑器只负责把房间状态映射为“更换干员/保持干员/跳过”三态，并原样保留未建模字段。

编辑与保存：

1. `infrastScheduleEditing.ts` 的状态变更只返回新对象，且只增删目标字段；空 `operators` 表示“未给出选人意图”，不能写成清空房间默认配置。房间三态为“更换干员/保持干员/跳过”，保持干员仍保留 `product`/`sort` 并按 Core 语义生效。
2. 服务端保存前按协议校验并原子写入；读取返回原文，不在读路径补默认值或改写字段。
3. `migrateTaskParams` 只归一化 `filename`（去空白）与 `plan_index`（历史字符串转非负整数），不读改写排班文件内容。
4. 编辑器未展示的字段保存时原样保留，由用户在原始 JSON 中维护。
5. 保存前校验文件名与当前已加载文档一致：文件名改动后必须先“加载”目标文件或“新建排班”，否则拒绝保存并提示，避免写错文件。

## 回归与关联

- 执行提交幂等：一次启动只发一次 `run_daily_flow`，停止按本页 `runId`；自定义换班缺文件与非法掉落目标阻止提交并选中任务。
- 排序：10px 激活阈值、长度与成员多重集合不变量、无效移动返回原引用、关闭游戏置底；浏览器释放 pointer capture 后拖拽仍提交，Escape/`pointercancel` 取消。
- 配置通道：schedule 完整单元提交、半失败重试、跨 remount 串行、迟到加载与 Activity 恢复不重读已 hydrate 的草稿。
- 定时：12:00 起候选整点、6 行上限、重复拒绝、24/60 循环与旧 `times` 往返兼容。
- 排班编辑：未触碰字段与未知扩展字段不被默认值覆盖；文件名与已加载文档不一致时拒绝保存。
