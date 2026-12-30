# 作业

本域维护作业页的搜索、预览、作业集/队列编辑、执行接线与逐项进度；服务端 Copilot 数据结构与 Run 语义见 [HTTP API](../../api/http.md) 与[执行身份与生命周期](../../architecture/execution.md)。

## 页面与数据

- 页面包含普通作业、保全派驻、悖论模拟 tab 与设备画面布局；作业输入/队列由 `combat` 领域状态持有（队列本地 key `la-pluma-copilot-queue-v1`，version 1），当前配置来自 `execution-profiles`，执行由 `useCombatExecution` 经 `task-execution` 控制器提交/观察。
- 搜索与预览适配 Go API：`GET /api/copilots?document=&level=&operator=&orderBy=&page=&limit=` 搜索（含已排除干员 `~` 前缀、分页/排序，结果与 PRTS 旧形状做适配；`orderBy=latest` 由服务端请求上游 `order_by=id`，响应仍保留 `latest`，非法排序归一为 `hot`）；`GET /api/copilots/{id}` 读取单作业详情与内容；`GET /api/copilot-sets/{id}?raid=&profileId=` 展开作业集条目与匹配信息；`POST /api/copilots/import` 导入本地/粘贴 JSON；`GET /api/copilots/stages` 读取 PRTS 关卡目录（字段 `stageId`/`code`/`name`/`category`/`zone`，服务端 30 分钟缓存并在刷新失败时短暂回退旧快照），弹窗关卡筛选使用该目录并在失败时显示错误与重试。
- 普通搜索进入页后台预取并按 Query 缓存；打开发现先展示缓存再后台刷新；关键词、关卡、干员包含/排除、排序是请求身份。搜索取消按代次与 AbortSignal 处理，旧响应静默，失败在弹窗内显示错误与重试，不把旧结果当当前结果。点击卡片打开预览/详情不改写输入；作业链接仅规范化 `prts://` 与 `prts.plus` 链接，解析后按需导入服务端受管目录执行，不恢复 `maa://` 别名。
- 本地 JSON 导入/粘贴提交 `{name,content}` 到 `/api/copilots/import`，成功后清空旧预览并按 `doc.title`、`opers`、`groups` 构造队列条目；关卡展示取上传响应 `stage`（服务端优先本地关卡目录代号，其次标题中的关卡代号或 `stageId`）并保留归一化 `stageId`，解析失败仍按文件名入队；非法 JSON 提示且不入队。预设编队判定与服务端一致（无 `opers`/`groups` 且 `stage_name` 匹配 `_s<数字>` 结尾）；上传路径仅用于队列执行，不参与 PRTS 预览。

## 作业集与作业队列

- 队列项字段：本地 id、来源（`link`/`set`/`file`）、`uri`、标题与详情、关卡/`stageId`、`apCost`、`presetFormation`/`supportsRaid`/`recommendedMode`、干员与分组元数据、已完成模式、`setId`/`setItemIndex`、`fileName`、加入时间等；同一 URI 只保留一项，最多 50 项；队列操作增删、排序、勾选/清空；勾选是会话状态，刷新默认全选。作业集链接展开为队列项，搜索结果可加入队列。
- 执行：
  - 只勾选当前预览作业集成员且 `setItemIndex` 递增时走作业集提交：`executeCopilotSetPlan` 读取服务端展开计划，跳过已完成条目，为每个条目导入 PRTS 内容后在单个 Run 中提交一个或多个 `Copilot` Step（`filename`/`copilot_list` 与模板/突袭/循环/编队/助战参数），并在 `POST /api/runs` 可选 `copilotProgress` 中携带 `{setId, entries:[{stepIndex, entryKey}]}` 映射；`continuous` 一次执行，`manual` 用 `pauseAfterEach:true` 在 step 边界 `paused`，页面调 `POST /api/runs/{id}/continue` 或 `/skip` 推进。服务端在对应 Step 成功时按 Run 的 profile 写入 `copilot_progress`（`entryKey` 为 `itemIndex:copilotId:mode`），失败、停止或跳过不写；暂停后继续成功的步骤照常写入，重复写入幂等更新完成时间，不依赖浏览器存活。`GET /api/copilot-sets/{id}` 随即可见新的 `completed`/`completedModes`，后续执行跳过已完成项。Run 元数据写入本地 `la-pluma-combat-run-meta-v1`（仅用于重建条目映射，不是完成事实）。
  - 混合来源、调整顺序、本地文件或未使用作业集时走作业队列提交：`executeCopilotQueue` 按队列顺序提交多 step（`onFailure` 对应 `failurePolicy`：`stop` 首败停止、`continue` 继续），manual 同样用 `pauseAfterEach`；PRTS 作业先导入内容，记录 `clientId` 映射与 mode。失败/跳过/继续由服务端 Run step 状态、`progress.copilot.items`（`loaded`/`observed`/`unverified`/`failed`/`stopped`/`not_started`）与 `paused` 状态投影，`observed`/`unverified` 展示为成功但保留未验证含义，错误保留原因。
  - 单作业执行 `executePredefinedTaskArgs` 构造单个 `Copilot`/`SSSCopilot`/`ParadoxCopilot` Step（`submitRunSteps`），同一 Run 内的 `copilot_list` 用于多作业/多模式；串行运行与停止由 Run 行为决定。
- 停止/继续/跳过都按当前 `runId`：`stopRun` 使用 `now`/`after-combat` 映射到服务端 `now`/`afterCombat`（作业不支持 afterCombat 由服务端拒绝）；`continueCopilotSet`/`continueCopilotQueue` 调 `/api/runs/{id}/continue`，`skipCopilotQueueEntry` 调 `/skip`；`run.state_conflict` 表示终态或状态已变化，按已结束或提示处理；`run.not_found` 清除跟踪身份。停止确认超时 15 秒解锁重试；等待态不算停止确认。`resetCopilotSetProgress` 调 `POST /api/copilot-sets/{id}/reset-progress?profileId=`（缺省解析 active profile；显式 profile 不存在或缺少可用 profile 返回错误），成功后服务端清空该 profile/set 的 `copilot_progress`，页面同步本地选择为全部索引、清除预览 `completedModes` 并重置当前项、失效作业集计划 query、作废旧 Run 展示。
- 视图投影：`copilotSetRun.ts`、`copilotQueueRun.ts` 读取本地元数据 + 服务端 `progress.copilot.items`/`taskResults`/`result.summary`；`run_copilot_set`/`run_copilot_queue` 仍是当前操作标识，缺少本地元数据或旧进度形状的 Run 使用回退解析。`executionProgress.ts` 从 set/queue 投影给出当前条目关卡/模式/第 N/M 项与已用时；终态通知由 `describe*Terminal` 生成，通知固定 id `execution`。Box 匹配来自服务端 `match`（依赖目标 profile OperBox 快照），无快照不伪造匹配。

## 验证边界

PRTS 搜索/详情/导入、队列与集合提交、手动 paused continue/skip、停止与终态展示需在真实服务与设备核对；真实 Core 对作业文件的执行、模板/突袭/助战参数效果与逐项回调时序不能由前端 mock 代替。
