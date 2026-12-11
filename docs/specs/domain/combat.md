# 作业

本域维护作业页的模式与面板组合、作业搜索与预览、作业集视图、本地作业队列与执行接线。本文件只记录本域的所有权与行为规则。

## 页面与面板

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳与工作区 | `pages/combat/CombatTasks.tsx`、`CombatWorkspace` | 页面只组合；工作区是唯一领域容器，创建模式、配置订阅、预览/搜索实例、执行订阅、队列实例、作业集选择与面板会话存储 |
| 作业类型与任务目录 | `CombatModeTabs`、`CombatTaskCatalog` | 模式段控件用共享 `SegmentedTabNav`，方向键只移动焦点，Enter/Space 激活；`taskName` 只用于展示 |
| 执行设置与高级字段 | `CombatSettingsPanel`、`CombatAdvancedFields` | 受控表单；单作业且队列为空时隐藏只对队列/作业集生效的“执行方式”与“队列策略”，隐藏不改变已保存值 |
| 来源栏、发现弹窗与详情层 | `CombatCopilotSourceBar`、`CombatCopilotDiscoveryDialog`、`CombatCopilotDetailLayer` | 输入值来自配置草稿；发现弹窗与详情层只消费投影；搜索与预览实例归工作区 |
| 干员筛选与匹配 | `CombatCopilotOperatorFilterDialog`、`CombatCopilotMatchDialog`、`model/operatorFilter.ts` | 包含/排除互斥；选项来自识别快照；匹配是客户端过滤，不改变服务端排序或总数 |
| 本次执行与页面级状态 | `CombatExecutionProgressPanel`、`CombatExecutionStatusPanel` | 进度面板只显示条目位置、关卡、模式与已用时；页面级区承载跨 tab 等待续跑与终态结果，不新建执行身份 |
| 作业队列 | `CombatCopilotQueuePanel`、`useCopilotQueue`、`copilotQueueStorage` | 队列条目与勾选由工作区实例持有；条目持久化，勾选是会话状态 |
| 队列 Run 投影 | `model/copilotQueueRun.ts` | 从 `run.progress` 与 `run.result.summary` 读取逐项状态、下一项与失败原因 |
| 作业集视图 | `model/copilotSetView.ts` | 纯模型：Run 归属、完成判定、待执行求差、续跑目标与下一项 |
| 命令与载荷 | `model/combatCommands.ts`、`utils/copilotUri.ts`、`model/copilotPayload.ts`、`panelState.ts` | 纯命令、URI 与载荷模型 |

状态边界：

- 配置只有一个订阅：工作区调用一次 `useUserConfig(combatConfigAdapter)`，面板不直接读写配置通道或配置 localStorage；队列持久化只由 `useCopilotQueue` 负责。
- 配置读取门控：`idle`/`loading` 渲染固定高度加载面板，`failed` 且无本地草稿时渲染错误与“重新加载”（`reload({force:true})`）；只有 `ready` 才渲染编辑器与执行入口。未 ready 时更新与终态 reconciliation 不推进草稿 revision。
- 预览、搜索与执行各只有一个实例：工作区各调用一次，卡片只拿投影与动作。
- 队列选择与作业集选择分开：`useCopilotQueue` 持有队列条目与勾选；`selectedCopilotIndexes` 只在预览作业集时恢复计划待执行项，并通过 `syncQueueSet` 同步到队列。
- 详情层不复制业务状态：只记队列条目 id，详情目标每次由条目静态字段与 Run 投影派生；条目删除或预览重建后找不到时关闭，不切到同索引的其他作业。
- `activeCombatMode` 不进入配置、Query、localStorage 或 URL。
- 作业进度绑定当前 `profileId`：作业集计划读取、执行、队列执行与重置进度都显式携带该 id；切换配置时取消在途预览、清空已显示预览并丢弃 `copilot-set-plan` 缓存，下一配置重新读取，不沿用上一配置的逐项进度。执行身份记录的配置与当前配置不一致时，本页不再把该 run 视为自己的执行。

面板会话存储（`model/panelState.ts`）：`copilotPreviewMode`、`copilotSearchKeyword`、`copilotSearchLevel`、`copilotSearchOperators`、`copilotSearchOperatorsEnabled`、`copilotSearchOperatorsRemember`、`copilotSearchOrder`、`copilotSearchMatch`、`copilotSearchView`、`paradoxSearchName`。工作区本身不订阅这些 store，因此输入只重渲染对应面板/弹窗，不推动队列、配置表单或另一张卡片；切换作业类型会卸载卡片 DOM，但 store 保留，识别方式与干员/匹配/视图偏好保留，关键词/关卡/排序在下次打开发现时重置。

| 状态 | 切换作业类型 | Activity 隐藏/恢复 | 真正卸载/刷新 |
| --- | --- | --- | --- |
| 当前作业类型 | 改变展示卡片 | 保留 | 回到 `copilot` |
| 配置草稿/pending | 不重建 | 保留，不重读已 hydrate 草稿 | 应用级通道继续持有 |
| 预览对象/loading/请求代次 | 保留，卡片重建不取消预览 | `stop()` 取消在途读取并保留已显示预览，恢复不自动重放 | 新会话，预览清空 |
| 搜索词、关卡、排序、识别方式、悖论词 | 保留 | 保留 | 重置 |
| 干员筛选/匹配/视图偏好 | 保留 | 保留 | 从界面偏好恢复 |
| 作业队列条目与勾选 | 保留 | 保留；条目已持久化 | 从本地存储恢复并全选 |
| 作业集待执行索引 | 保留 | 保留 | 重置；预览成功后按计划进度恢复并同步队列 |
| 队列 Run 投影与继续/跳过在途 | 保留 | 按同一 Run 身份恢复，在途标记重置 | 控制器按持久化身份恢复 |
| 页面级等待与终态结果 | 保留 | 始终从当前 Run 投影读取 | 新提交开始清空结果 |

## 搜索与预览

| 资源 | 读取策略 |
| --- | --- |
| 普通搜索 `GET /agent/copilot/search` | 默认请求进入作业页时预取并缓存 5 分钟；打开发现先展示缓存再后台刷新，刷新不显示 loading、不阻塞输入；关键词/关卡/干员/排序变化重读 |
| 关卡目录 `GET /agent/copilot/stages` | 发现弹窗首次打开时读取，30 分钟内复用，失败可重试 |
| 悖论搜索 `GET /agent/paradox/search` | 已提交的干员搜索词 |
| 单作业 `GET /agent/copilots/:id` | 预览按钮复用新鲜缓存 |
| 作业集成员 `GET /agent/copilot-sets/:id` | 仅在计划不可用/为空时读取 |
| 作业集计划 `GET /agent/copilot-sets/:id/plan?raid=` | 计划优先；Run 终态刷新强制重读 |

- key 只放影响响应的输入：识别方式、预览按钮、选中索引与未提交的搜索文字不进入 key。
- 搜索请求是缓存身份：关键词、关卡、干员包含/排除、排序与分页共同组成 key；旧 key 的迟到响应只写旧缓存。
- 预览不建立第二份 key：组合读取用 `fetchQuery` 复用资源 key，不额外缓存“预览结果”。
- 搜索与预览都不轮询；Activity 显示时按 Query 新鲜度重取，不自动重放用户操作。
- 写后只失效受影响的 key：重置进度成功后失效该作业集的 `copilot-set-plan` 前缀；Run 终态后的进度刷新把新计划写回同一 key。

搜索取消与旧响应：`useCopilotSearch`/`useParadoxSearch` 记录代次；提交搜索用 `fetchQuery` 强制重读，返回 `success`/`failed`/`cancelled`；输入变化调用 `cancel()` 推进代次并 `cancelQueries`，Query 的 `signal` 中止 fetch；Activity 隐藏/卸载调用 `cancel()`，显示时不自动重放；代次不匹配的 Promise 返回 `cancelled`，不提示、不自动填充。

失败分类：`api`/`contract` 直接展示服务端或载荷消息；`transport` 或未知错误展示 `搜索失败: …`；取消不展示为失败。同一提交词再次搜索失败时 Query 保留上次成功结果，但弹窗显示错误与“重试”，不把旧结果当当前结果；切换提交词时新 key 无旧数据，列表清空并显示错误态；默认列表后台刷新失败也设置错误并保留旧缓存，失败不覆盖显式搜索结果；错误在取消、重置与成功读取后清空，搜索中优先显示占位。

关卡筛选：客户端从 `/agent/copilot/stages` 读取目录（30 分钟 TTL，失败可重试），选中后以内部 `stageId` 请求搜索；Popover 非模态，外部点击或 Escape 关闭并归还焦点，Escape 先关 Popover 再关发现弹窗；选项对 `code`/`name`/`zone` 去重，首次渲染 50 条并在滚动近底时追加。冷缓存首次搜索可能缺少 `stageCode`/`stageLabel`，后续搜索补全；目录查不到时搜索结果仍成功返回。服务端保留 `level` 的 code/name 解析与 400 `AGENT_COPILOT_STAGE_AMBIGUOUS`（`details.candidates`）、404 `AGENT_COPILOT_STAGE_NOT_FOUND`、502 `AGENT_COPILOT_STAGE_CATALOG_UNAVAILABLE`。

预览会话 `CopilotPreviewSession`：`load` 解析目标 → 取消上一次读取 → loading → 组合读取，只有仍当前的结论写状态；`refreshSet` 在 Run 终态后静默强制重读并只在仍是同一作业集时合并；`resetProgressView` 只把 `currentIndex` 归零；`clear` 取消并清空；`cancel` 取消并保留已显示内容；`start`/`stop` 对应 Activity，停止只取消本地等待，恢复不自动重放。每次读取递增 request id 并创建 `AbortController`，取消时对登记的精确 key 调用 `cancelQueries({exact:true})`。

读取顺序：

1. 作业集计划成功直接构造成员列表。
2. 计划失败或返回空 `items` 时回退成员列表 + 并发单作业详情；单个详情失败保留 `prts://<id>` 占位，仍可执行。
3. 计划与成员都失败返回 `failed`（transport/unknown 前缀“网络错误:”）。
4. 成功但没有成员返回 `empty`，提示“作业集不存在或为空”。
5. 单作业详情 `status_code=200` 且可解析才展示，否则 `empty`（“作业不存在”）。
6. 旧探测：仅“自动”模式且输入不以 `prts://` 开头时同时读取单作业与成员，作业集优先；保留 404/400 组合的“按作业集处理”兜底。

请求或服务端失败不伪装成“作业不存在”；成功但为空的响应才显示不存在/为空；`cancelled` 始终静默。

### 作业集视图

| 规则 | 行为 |
| --- | --- |
| Run 归属 | 只有 `setRun.setId === preview.id` 且未被重置进度作废（`dismissedRunId`）的 Run 提供逐项结果 |
| 待执行 | 页面选择减去已满足当前 raid 完成条件的作业（持久化 `completedModes` ∪ 本次成功条目的模式）；失败与未开始保留 |
| 完成条件 | 当前 raid 要求的每个模式都被覆盖才算完成；成功条目的 `mode` 缺失或无法识别时不归属任何模式，保持待执行 |
| 失败/终止/已执行 | 失败、已终止与跳过分别计数，主动终止不计失败；已执行按条目统计到作业，全部模式跳过或待执行的不计 |
| 下一关 | 仅在 `isWaitingForNext` 且非 `isAutoStopping` 时展示 |
| 续跑目标 | 等待项索引优先，否则第一个待执行索引，否则 `-1` |
| 当前项投影 | 优先 Run 当前项，其次续跑目标，否则第一个作业；越界回退第一个作业 |
| 完成计数 | `max(0, 选择数 - 待执行数)` |

队列同步：预览作业集成功后调用 `syncQueueSet(setId, buildCopilotQueueEntries(preview), checkedIndexes)`；同一 `setId` 的既有条目按 `setItemIndex` 复用 id 与加入时间，新成员块放回原位置，其他来源不动；合并结果按 URI 去重并裁剪到 50 项。`checkedIndexes` 来自计划中仍待执行的索引或本页恢复的选择；历史已通关成员保留在队列中但不勾选。`deriveCopilotSetView` 的 `selected` 由队列中属于当前作业集且被勾选的 `setItemIndex` 组成。

### 搜索、执行与页面路径

- 默认列表：进入作业页后后台预取热度列表；打开发现先渲染缓存，再后台刷新同一 key，刷新不显示 loading；失败保留缓存但显示弹窗内错误与重试，不把旧缓存当当前结果。
- 搜索参数：关键词（`document`）、关卡（`level`）、干员包含/排除（`operator`，排除项 `~` 前缀）与排序（`hot`/`latest`/`views`）；关键词、关卡与干员搜索统一用 `SearchField`，清除只在有值时出现，清空后焦点回到输入框、重置本地分页计数并取消在途搜索，不自动重搜；关键词仍按 Enter 提交。点击卡片只打开详情预览，不改写主输入、不标记已选中；弹窗保持打开，详情抽屉叠在其上，关闭后仍停留在原结果列表。
- 分页：首屏 30 条，滚动近底且 `hasNext` 时追加下一页并按 URI 去重；新的关键词/关卡/干员/排序搜索丢弃已追加页。
- JSON 导入：链接输入框内的导入按钮读取本地 JSON；从文件管理器复制 JSON 文件后粘贴走同一通道。两条路径都提交 `POST /api/copilot-files`，成功后清空旧预览，并把 `doc.title`、`opers`、`groups` 解析成队列条目；关卡优先使用上传响应的 `stage`/`stageId`，缺失时回退文件 `stage_name`；解析失败仍按文件名入队；非法 JSON 提示错误且不入队。预设编队判定与服务端一致（无 `opers`/`groups` 且 `stage_name` 匹配 `_s<数字>` 结尾）；队列 Run 提交 `source:'file'` 与服务端受管路径，受管路径不参与 PRTS 预览。
- 执行模式：`app`/`cli` 都映射 `continuous`，`manual` 保留逐步等待。难度 `auto` 时服务端读取作业 `difficulty`；手动难度用用户选择。
- 队列执行：只勾选当前预览作业集成员且 `setItemIndex` 严格递增时走作业集提交（`run_copilot_set`）；混合来源、重排后的成员或本地文件走 `run_copilot_queue`。客户端按队列顺序提交 `{clientId, source, copilotId|filename, mode}`，`mode` 来自全局突袭设置，预设编队提交 `normal`；`executionStrategy` 映射 `failurePolicy`（`stop` 首败停止，其他按 `continue`）。队列非空时头部“立即执行”执行已勾选队列并提示数量；无勾选时提示先勾选；运行、等待或提交在途不显示提示。
- 停止/继续/跳过：队列停止复用 `stop()`；manual 等待时“开始下一项”调 `continueCopilotQueue`，“跳过此项”调 `skipCopilotQueueEntry`，都只针对当前 `runId`，不新建 Run。停止请求成功但 15s 内看不到 `stopping`/终态时解锁按钮允许重试；等待态不算停止确认，不触发该超时。重试按原 Run 的失败步骤确定作业与模式，已成功模式不重试。
- 等待态跨 tab：manual 作业集或队列进入等待后，普通作业 tab 由卡片头部与队列面板提供继续/跳过；切到保全派驻或悖论模拟时由 `CombatExecutionStatusPanel` 提供同一动作，仍经工作区 handler 调 `continueSet`/`continueQueue`/`skipQueueEntry`，不新建 Run；异集合等待不显示“下一关”；页面级等待区不重复渲染“终止执行”。
- 终态结果常驻：`useCombatExecution` 在宣告本页观察到的终态时生成 `terminalResult`，所有 tab 显示 `role="status"`、`aria-label="本次执行结果"`，不提供重新执行；运行中或等待中不显示旧结果，新提交开始清空。Toast 只保留终态、错误与停止受理等一次性提示。
- 逐项结果：set-backed 执行读 `CopilotSetView.itemStatuses`；队列 Run 读 `CopilotQueueRunProjection.statuses` 并优先于作业集投影。同一 `clientId` 的普通与突袭步骤归到同一队列行；`summary.taskResults` 是逐项状态唯一来源，`summary.errors` 只补缺失的失败原因。
- 本次执行进度只补充别处没有的事实：`progress.currentStep`/`totalSteps`（按“项”不按“关”，both 展开的普通与突袭共用关卡名）、当前关卡、模式与已用时；运行状态与停止按钮留在执行卡片，逐项结果与计划计数留在列表与续跑进度。
- 重置进度：确认后调用 reset 端点、全部索引回待执行、预览 `currentIndex` 归零、失效该作业集计划缓存、作废旧 Run 的逐项展示。

### 兼容格式

| 载荷 | 兼容处理 |
| --- | --- |
| PRTS 代理 | 接受 `{success,data}` 信封与直接 `{status_code,data}`；`content` 可为 JSON 字符串或对象；服务端追加的 `stage`/`stageId` 优先于 `stage_name` |
| 单作业内容 | `doc.title` 缺失回退“未命名作业”；`opers`/`groups` 拼成“名字、[组名]”；无展示项为“未知” |
| 作业集成员 | `data.copilot_ids` 接受数字或数字字符串；丢弃 0、负数、小数与重复项 |
| 作业集计划 | `items` 与 `entries` 必须同时存在；`completed` 条目按 `itemIndex` 折叠为 `completedModes`；`stage` 缺失时名称回退“作业 #id” |
| 搜索结果 | 接受信封/原始载荷；缺 `uri` 的条目丢弃；`recommended` 只有带 `uri` 才显示；`views`/`hotScore` 缺失按 0 |
| 作业队列存储 | `la-pluma-copilot-queue-v1` 只接受 `{version:1, entries:[...]}`；版本不符或损坏返回空队列；逐项校验 `id`/`uri`/`source`，丢弃重复 URI，截断到 50 项 |
| 本地作业元数据 | `doc.title`、`stage_name`、`opers[].name`、`groups[].name` 缺失或非字符串按缺省处理；上传响应缺失 `stage`/`stageId` 时回退 `stage_name`；解析失败仍以文件名入队 |
| 队列 Run | 请求体 `{queueId?, name?, mode?, failurePolicy?, entries[], options?, waitForCompletion?}`；`entries` 1–50 项且 `clientId` 唯一；按 `clientId` 合并 `taskResults`，不按数组下标猜状态 |
| 队列继续/跳过 | 只接受 `operationId=run_copilot_queue` 且 `state=waiting` 的 Run；`MAA_EXECUTION_BUSY` 保持 waiting，`AGENT_COPILOT_QUEUE_SESSION_LOST` 需重新提交，终态返回 `alreadyTerminal` |
| 旧探测 | `prts://<id>` 的自动模式按单作业处理，不猜同 id 作业集；prts.plus 链接继续探测 |
| 执行 | raid `1`/`2` 规范化为 `raid`/`both`；未带 s 前缀的作业集在预览与执行时补 `prts://s<id>` |

## 回归与关联

- 搜索/预览旧响应裁决：代次与 request id 不匹配一律静默 `cancelled`，取消经 tracked key 精确中止 fetch；请求/服务端失败显示网络或服务端消息，不伪装“作业不存在”；搜索失败在弹窗内显示错误与重试，不回落旧结果、默认列表或空态；持有干员读取中或失败时卡片标记“拥有状态未知”。
- 预览读取顺序：作业集计划优先、失败回退成员列表；`empty` 只用于成功但为空的真实内容。
- 作业集视图：Run 归属与重置作废、待执行求差、`failed`/`stopped` 计入失败、续跑目标与当前项回退；`app`/`cli` 映射 `continuous`。
- 作业队列：URI 去重、50 项上限、排序与删除只改顺序或成员；作业集同步按 `setItemIndex` 复用 id 与位置，历史已通关成员保留但不勾选；本地存储版本不符或损坏时回到空队列。
- 执行路径：仅当前预览作业集的勾选成员且索引递增时走 `run_copilot_set`；混合来源、重排或本地文件走 `run_copilot_queue`；队列为空时可直接运行输入的单作业，非空队列无勾选时提示选择。
- 队列 Run：`queueRun.statuses` 按 `clientId` 覆盖行状态，`nextEntry` 驱动 manual 开始下一项/跳过，终态失败条目驱动重试失败项；`failurePolicy` 来自 `executionStrategy`。
- 等待与结果：等待态跨 tab 可继续，普通作业 tab 不重复渲染页面级等待区；终态结果跨 tab 常驻并使用 `role="status"`，运行中或等待中不显示旧结果；异集合等待不泄露“下一关”。
- 详情层：预览成功或点击队列行打开同一详情层；点击列表卡片时先以条目数据打开，详情到达或失败后清空乐观目标；桌面（含 stacked）用 `Sheet` + `Popup` 自组合，手机用 `SheetContent`；详情字段用 `Field` 组合而非 `dl`/`dt`/`dd`。
- 局部状态隔离：搜索/识别方式输入不推动作业集列表渲染，面板会话跨卡片卸载保留。
