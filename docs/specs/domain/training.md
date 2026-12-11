# 养成

本域维护养成页的队列、设置与计划：队列写入走模块级串行命令，设置所有者维护版本并裁决旧响应，计划所有者按队列版本与游戏上下文判断预览有效期。

## 页面与面板

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳与工作区 | `pages/training/OperatorTraining.tsx`、`TrainingWorkspace` | 工作区汇合队列快照、设置 revision、计划 basis、失效订阅与选择器开关；页面只组合 |
| 队列列表与撤销 | `TrainingQueuePanel`、`TrainingUndoToast` | 操作成功后焦点回到队列标题；撤销提示 8 秒自动关闭，悬停/焦点/pending 暂停 |
| 当前目标材料 | `TrainingMaterialsPanel` | 只从队列首位派生，不读取资源 |
| 计划展示与范围 | `TrainingPlanPanel` | 持有 `current`/`all` 局部状态；生成/应用/同步调用工作区回调 |
| 设置开关 | `TrainingSettingsPanel` | 只把实际变更字段作为 patch 交给设置所有者；快照未就绪时禁用并给出可访问说明 |
| 添加干员 | `OperatorPicker` | 候选/计数 Query、筛选、搜索、分批渲染与头像缓存 |
| 纯模型 | `operatorRows.ts`、`recognition.ts`、`materials.ts`、`planDisplay.ts` | 不访问 React、Query、命令所有者或网络 |
| 领域所有者 | `queueCommands.ts`、`settingsCommands.ts`、`planCommands.ts` | 模块级；写链、写后刷新、fallback、版本与失效发布都在此 |

状态边界：

- 页面无请求：`OperatorTraining` 不导入 API、Query、领域命令或 localStorage；设备画面由 `DeviceMonitorLayout(standard)` 的 monitor 列渲染。
- 共享版本边界在工作区：队列快照、`queueRevision`、`settingsRevision` 与队列快照中的 `gameDate`/`clientType` 在页面侧合流；计划所有者生成/应用前用 `currentBasis` 做同样的四项合并校验。
- 队列写入归领域命令：工作区把 QueryClient 注入 `useTrainingQueueCommands()`，把 `add`/`remove`/`undo`/`reorder` 意图交给所有者；写后刷新、重复合并、`uncertain` fallback 与失效发布不在组件里。写入失败后的权威重读由工作区统一收尾。
- 错误位置：队列区与选择器内显示同一份 `operationError`，由工作区持有，避免两个面板各存一份。
- 面板局部状态不持久化：筛选、搜索、分批游标、计划范围与选择器开关在真正卸载/刷新后回到默认值。

| 状态 | Activity 隐藏/恢复 | 真正卸载/刷新 |
| --- | --- | --- |
| 选择器开关 | 保留，恢复后仍打开 | 关闭 |
| `operationError` | 保留 | 清空 |
| 移除后的撤销快照 | 保留，提示重新计时 8 秒 | 清空 |
| 状态/职业/稀有度/未精二筛选 | 保留 | 默认（可养成、全部职业/稀有度、未精二） |
| 搜索词、分批游标 | 保留 | 空搜索、72 行 |
| 头像缓存 | 保留 | 清空 |
| 计划范围 | 保留 | `current` |
| 队列/设置/计划/pending | 所有者与 Query 不随页面重建 | 所有者、缓存继续存在；计划状态保留到所有者动作重置 |

选择器关闭只卸载 Dialog 内容，组件常驻，因此搜索、筛选与游标再次打开时保留；候选/计数 Query 在选择器挂载时启动，随页面首屏并行读取，关闭不取消已完成读取。状态筛选切换会把“未精二”重置为 false（`status==='all'` 时）。计划范围只在真正卸载时清空，切换范围立即作废旧预览。

候选与计数读取：

- 候选失败清空列表并显示可重试错误；候选错误的重试同时刷新候选与计数。计数首次失败且无缓存时显示 `-` 并提供“重试计数”；有旧值时保留旧值，不显示重试。共享目录读取失败同样使候选失败；仅计数失败时保留候选列表。
- 候选 `status=all` 且端点返回空列表时，在同一 queryFn 内读 `game-data` 的目录与持有干员补齐；其它状态直接用端点行，不建立第二套 key。
- 候选响应带 `recognition`（`status`、`total`、`owned`、`unknown`、`missing`）：完整识别才把目录内条目算作确认未拥有；部分识别只确认已识别拥有的干员，其余归 `missing` 并作为 `unknown`。非 `complete` 时展示识别提示，未确认拥有状态的候选行显示“未识别”且不可加入；旧服务端缺字段时静默，不伪造完整识别。
- `trainable`/`owned` 取候选端点行数，`owned` 为空回退持有干员快照；`all` 取目录按稀有度过滤后的行数，不应用“未精二”。新 `all` 为 0 不覆盖旧值；`mergeTrainingStatusCounts` 通过结构共享保持引用稳定。
- 筛选切换由 key 隔离；职业筛选在客户端按候选行过滤，不新增 key；候选行 `profession` 在材料数据中为中文、目录回退时为英文，筛选统一归一后匹配。

纯模型：

- `operatorRows`：搜索去空白并忽略大小写；空搜索返回新数组；每次渲染 72 行；空态优先搜索/职业/稀有度，再按状态；已入队优先于未识别/未拥有/缺数据文案。
- `recognition`：完整识别不占位；`missing` 提示先完成识别；`partial` 按未确认数量提示；缺识别概要时静默。
- `materials`：龙门币追加在普通材料之后并作为缺口计数；空队列返回固定标题与说明；进度保持服务端原值。
- `planDisplay`：`openStages` 优先（包括空数组），否则按 `isOpen !== false` 过滤；理智回查完整 `stages` 的 `sanityPerRun`；焦点顺序为计划焦点 → 计划首位 → 队列当前 → 未设置。

计划中的 `isOpen` 与 `summary.todayOpenResourceStages`/`todayClosedResourceStages` 由服务端按连接 profile 的游戏日（时区 + 每日 04:00 日界）判定，与总览、执行跳过同源；`summary.gameDate`/`clientType` 标明判定所用上下文。资源收集全开放期间服务端把该服务区所有资源本按开放处理；计划生成未显式传客户端类型时读取连接 profile，队列变更与 `POST /training/sync` 的自动同步不会退回连接默认时区。

## 队列存储与 profile 作用域

养成队列按执行配置隔离，文件为 `data/profiles/<uuid>/training-queue.json`；`/api/agent/training/*` 接受可选 `profileId`（query 或 body），缺省使用 `activeProfileId`。队列读取、入队、移除、排序、设置、任务流程同步与计划生成/应用都使用同一 `profileId`；前端命令上下文携带当前 `profileId`，没有当前配置时拒绝写入而不是回退到其他配置。候选列表与仓库快照也按该配置读取。`revision` 仍只由队列成员与精英目标计算，不包含设置。

计划应用回写 `profiles[profileId].taskFlow`（而非旧 `automation-tasks.json`），随后只重新注册引用该配置且已在注册表中的计划 cron；未注册的计划不因应用而创建。定时注册失败仍按部分成功上报，队列与流程已落盘不回滚。

## 队列命令

| 命令 | 端点 | 写后刷新 | 刷新失败 fallback |
| --- | --- | --- | --- |
| `add` | `POST /agent/training/queue` | `GET /agent/training/queue` | 在最新缓存末尾补入本地构造项 |
| `remove` | `DELETE /agent/training/queue/:operatorId` | 同上 | 从最新缓存移除；保留 `{item,index}` 供撤销 |
| `undo` | `POST /agent/training/queue`（带 `position`） | 同上 | 在最新缓存原索引（按长度夹紧）插回 |
| `reorder` | `PUT /agent/training/queue/order` | 同上 | 在最新缓存把该干员移到目标索引 |

完成条件：写入响应 `success===true` 且随后队列读取成功并覆盖 `training/queue`，才是 `applied`；只有写入成功、刷新失败是 `uncertain`；写入失败是 `failed`，缓存与页面保持原样；重复命令被合并或目标已达成是 `ignored`，不提示。

串行与合并：

1. 执行时读取最新快照：命令参数只表达意图（操作谁、目标索引、撤销哪项），排序 payload 在执行时由最新队列生成，不在点击时冻结。
2. 同一干员的 pending `add`/`remove`/`undo` 只保留一个请求；`reorder` 总是排队，执行时按最新位置判断是否仍需写入。
3. 无快照时不做乐观写入；写入前后各取消一次在途队列读取（`cancelQueries`，读取必须传 `AbortSignal`），避免写入前的旧快照在写入后提交；写入失败且此前无快照时页面重新首屏读取。
4. 版本裁决在读取侧：队列快照带服务端 `revision`（成员与精英目标）与 `lastUpdated`，页面比较后作废旧计划；`revision` 不含设置。命令不发送条件写，跨客户端仍由服务端串行化。
5. 排序目标已不在最新队列时返回“队列已变化，请重新排序”，不发送可能回退他人更新的全量顺序。

写后刷新与 `uncertain`：

- fallback 以命令完成时缓存中的最新队列为基准，不丢期间到达的外部刷新。
- fallback 保留 `settings`、`revision` 与 `flowSync`（优先写入响应），写入 `uncertain` 文案；revision 裁决顺序：写后缓存快照已推进则用缓存 revision，否则用写入响应 `queueRevision`，最后回退缓存。
- `uncertain` 是快照字段而非独立页面状态；下一次权威读取不带该字段，状态自然清除。
- 撤销写前读最新快照：干员已存在返回 `ignored` 不发起 add；工作区随权威队列更新清除 toast，外部队列已包含该干员时不显示 toast。
- 页面在 `uncertain` 或“有数据但重取失败”时显示警告条与“重新加载”，并禁用计划预览/应用；重载成功后警告消失。写入失败也触发一次权威重读。
- 写入成功但刷新失败仍发布失效（服务端已变化）；本页不为自己的发布做第二次重读。

失效联动：写入确认成功后发布 `cause:'training-queue'`，并带 `detail:{source:'training-queue-command'}`；具体作用域与 `synced` 条件见[失效总表](../../architecture/data.md#4-共享资源归属与失效端口)。`TrainingWorkspace` 忽略带该 detail 的发布（权威快照已写入同一 key），外部发布仍触发重读。候选与计数不因队列写入失效。计划在命令开始时立即作废（包括撤销），读取到 revision 变化时作废，设置版本变化时作废，游戏日/客户端类型与冻结值不一致时隐藏详情与应用入口。

生命周期：队列所有者是模块级单例；Activity 隐藏只注销页面 Effect，不中断串行链与写后刷新；隐藏期间完成的命令仍写应用级 Query 缓存。真正卸载后重挂载从缓存读取结果；pending 显示取决于命令是否完成，不由旧页面闭包维护。首屏 `useTrainingPlan()` 把队列快照交给计划所有者，采用 `flowSync` 并把 `settings` 交给设置所有者 hydrate；用户先编辑设置则不采用迟到的首屏值。

## 设置与计划有效期

| 内容 | 所有者 |
| --- | --- |
| 设置值、已确认值、本地 revision、串行写链 | `TrainingSettingsOwner` |
| 计划状态、生成/应用/同步、失效发布 | `TrainingPlanOwner` |
| 设置状态订阅与编辑入口 | `useTrainingSettings`（薄适配） |
| 版本前提与可用性 | `planValidity.ts`（纯函数） |
| 队列快照与队列写入 | `queries.ts`、`queueCommands.ts` |

约束：

- 设置只有一份可写真相：页面不持有 settings state、request id 或写队列；显示值与提交值都来自所有者。
- 提交在模块级串行：同一时刻只有一次 `PUT /agent/training/settings` 在途；后续编辑排在后面，每次只提交实际变更字段（patch），服务端合并后返回完整设置，隐藏字段不被默认值覆盖。
- 只有最新编辑的响应能改变页面值：旧响应成功只更新内部 `persisted`；旧失败不回滚新草稿、不提示。
- 计划前提是版本与游戏上下文，不是快照副本：只保存 `{queueRevision, settingsRevision, gameDate, clientType}`；任一项变化即作废旧计划。

设置版本由客户端维护（服务端 `PUT` 返回归一化设置，队列 `revision` 只覆盖成员与精英目标）：

| 事件 | 页面值 | `persisted` | `revision` |
| --- | --- | --- | --- |
| 内容不同的编辑 | 立即新值 | 不变 | +1 |
| 最新写入成功 | 采用响应归一化值 | 更新 | 值变化时 +1 |
| 旧写入成功 | 不变 | 更新 | 不变 |
| 最新写入失败 | 回滚 `persisted` | 不变 | 值变化时 +1 |
| 旧写入失败 | 不变 | 不变 | 不变 |
| 首次成功快照 hydrate / 显式重载 | 采用服务端值 | 更新 | 值变化时 +1 |

`revision` 只表示可观察值变化，不表示请求次数；内容相同的编辑返回 `ignored`，不发请求、不递增。队列快照的 `settings` 未就绪时两个开关禁用并给出说明，计划生成与应用入口同样不可用；就绪后只发送被切换字段的 patch。

每次写入确认成功发布 `{resources:['training-plan'], cause:'training-settings', detail:{source:'training-settings-owner'}}`；失败不发布。本页旧计划已由编辑与 revision 立即作废，该发布供其他订阅者；本页忽略带该 detail 的发布。写入失败显示“设置保存失败，已恢复原设置”；网络失败无法区分未写入与响应丢失，当前先按未写入回滚，下一次权威读取若返回不同设置则采用并使计划失效。

加载与外部变化：

- 首次 hydrate 采用首个成功队列快照的 `settings`；用户已编辑过则不采用迟到的首屏值。
- 队列命令的写后快照只更新队列与计数，不改变设置显示值。
- `TrainingPlanOwner` 的权威重读在读取期间本地设置无在途写入且 revision 未变时采用服务端 `settings`，因此“重新加载”、生成前强制读取、外部 `training-queue`/材料/仓库失效都能发现另一客户端的设置修改并使旧计划失效。
- 所有者模块级，隐藏/恢复只影响订阅；真正卸载后重挂载仍用同一设置值与 `persisted`，旧提交先于新提交。已 hydrate 的所有者不会因重挂载后的首个队列快照再次采用外部值，外部变化仍需一次权威重读。
- 失败重试没有单独按钮：用户再次切换即产生下一份 patch；`syncState` 与错误保留到下一次成功写入或采用不同服务端值。

设置单独变化不会通过队列 `revision` 被其他客户端感知；本客户端需要一次队列重读才能采用外部值。跨客户端同时写入仍是最后写入生效。

### 计划有效期

```ts
interface TrainingPlanBasis {
  queueRevision: string | null
  settingsRevision: number
  gameDate: string | null
  clientType: string | null
}
```

生成时从响应 `summary` 捕获 `gameDate`/`clientType`，当前 basis 从队列快照读取。以下任一情况使 basis 失效：

- 队列 revision 变化：本页增删/排序/撤销（命令开始即作废）、识别/材料刷新、另一客户端造成的成员或精英目标变化；
- 设置 revision 变化：编辑、写入归一化、失败回滚、权威重读采用外部设置；
- 游戏日或客户端类型与当前队列快照不一致：双方都有值时比较，任一侧缺失（旧服务端或旧计划）不单独判旧，交给服务端应用门禁；
- 计划范围切换、应用失败、同步重试发现新 revision 等既有路径仍直接清空预览。

作废同时清空计划与计划错误，页面回到“队列变更后需重新预览”的占位；`invalidate()` 不清除部分成功 warning。

**生成**：检查有队列、非 busy、队列刷新未失败、设置就绪 → 强制读取权威队列（失败则报错）→ 冻结 `queueRevision` 与当前设置版本 → `POST /agent/training/plan` → 响应 `queueRevision` 与 freshQueue 不符时刷新队列并提示重新预览 → 从 `summary` 捕获上下文并与实时队列/版本比较，变化则刷新队列、丢弃响应并提示“计划前提已变化” → 通过则提交 `plan` + 四项 basis。生成前重读可能采用外部设置并推进 revision，所有者在重读完成后重新取号再冻结 basis；响应返回时仍按实时版本校验。旧服务端未返回 `summary` 时上下文字段为 `null`，客户端不主动判旧。刷新失败时预览按钮禁用，所有者再次拒绝；重复点击在生成期间返回 `ignored`。

**应用**：按钮只在 `plan` 存在、basis 与当前队列/设置/游戏日/客户端类型一致、非 busy、队列刷新未失败且设置就绪时可用。提交的 `plan` 必须保留服务端返回的 `queueRevision`、`openStages` 与 `summary`；`openStages` 存在（包括空数组）即为权威，不得剥离或回落 `stages`。

所有者提交前：

1. `userConfigCoordinator.settle([USER_CONFIG_KEYS.automationTasks])` 等待本设备 automation 配置已入队保存完成；仍有未确认草稿时拒绝应用并提示先同步配置。
2. 排空后重新校验四项 basis 与刷新状态，再读取设置所有者最新值提交。
3. 服务端确认后按[失效总表](../../architecture/data.md#4-共享资源归属与失效端口)发布应用作用域（`cause:'plan-applied'`，`detail` 含关卡数、流程名与可选任务名），然后强制重读队列。
4. 服务端以新 automation 配置重新注册已存在的默认定时任务；注册失败（含只有部分时间点成功）时响应 `scheduleSync` 为 `{attempted:true, success:false}`，所有者保留已应用计划并显示可重试的部分成功提示。重读队列失败同样返回 `partial`，不重复提交应用请求。

服务端写入前按当前连接 profile 的游戏日、归一化客户端类型与实时关卡开放状态复核；跨日、切服或计划内关卡关闭返回 409 `AGENT_TRAINING_PLAN_STALE`。所有者清空 plan/basis、重读队列并按原因提示重新预览，已存在的部分成功 warning 保留。队列刷新失败警告中的“重新加载”先作废旧预览；计划面板部分成功提示中的“重新加载”只重读队列，不清除已应用计划与无关 warning。应用成功保留预览；应用失败清空计划并重读队列。部分成功 warning 不被无关 `invalidate()` 清除；重新生成会清空，重新应用按新结果替换或恢复。

页面接线：设置开关先立即作废旧计划，再提交变更字段 patch；快照未就绪时禁用，处理器提前返回。`useTrainingPlan()` 订阅所有者状态并注入 QueryClient、设置所有者与队列 pending；队列快照变化统一交给所有者观察（revision 变化作废旧计划、空闲时采用 `flowSync`），页面用快照 `gameDate`/`clientType` 判定 basis。队列命令失败显示操作错误并触发一次权威重读；重读失败由队列面板警告接管。撤销 `ignored` 时清 toast、不报错；外部队列已包含被移除干员时也清 toast。pending 按 add/remove/undo 分组，全局 `busy` 由任意 pending 决定。

## 回归与关联

- 队列命令串行且执行时读取最新快照：重复添加合并、排序不合并；写成功与刷新成功分开（`uncertain` fallback）；写前取消在途读取；目标干员消失时拒绝排序；撤销在最新快照已含该干员时短路 `ignored`；写失败后工作区重读权威快照。
- 设置所有者串行提交并裁决旧响应：每次只提交 patch，只有最新编辑能改变页面值，最新失败回滚 `persisted`，首次 hydrate 只采用一次；快照未就绪时不写默认隐藏字段。
- 计划有效期：四项 basis 任一变化即作废旧计划（单侧缺失的上下文交给服务端兜底），队列命令开始即作废；应用前等待 automation 配置排空并在 pending 时拒绝；部分成功保留计划并提示，warning 不被无关 `invalidate()` 清除。
- UI 契约：四个面板保留 `role="region"`/`aria-labelledby` 与既有标题 id；队列标题可接收焦点并在操作后回归；添加入口是队列卡右上角 `aria-label="添加干员"` 的图标按钮；选择器 toolbar 保留 `role="toolbar"`、roving `tabIndex` 与方向键/Home/End；`data-training-operator-name` 与 `data-training-stage-row` 锚点不变；材料表保留 `aria-label="材料筹备明细"` 与 `scope="col"`。
- 失效发布：写成功才发布，本页忽略自己的 `detail.source` 发布；显式应用、synced 队列写入与设置保存的作用域见[失效总表](../../architecture/data.md#4-共享资源归属与失效端口)。
