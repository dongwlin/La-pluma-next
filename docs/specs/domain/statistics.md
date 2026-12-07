# 统计与识别

本域维护统计页的四类资源读取、筛选与排序、掉落周期，以及仓库/干员识别与材料刷新的命令生命周期。

## 页面与面板

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳与工作区 | `pages/statistics/DataStatistics.tsx`、`StatisticsWorkspace` | 工作区是当前 tab、命令投影与失效订阅的唯一容器；页面只组合 |
| tab 分段 | `StatisticsTabs` | 共享 `SegmentedTabNav`；方向键只移动焦点，Enter/Space 或点击才切换 |
| 干员/仓库/掉落面板 | `OperatorPanel`、`DepotPanel`、`DropPanel` | 面板持有筛选、排序、掉落周期与图标缓存；资源读取归领域 Query |
| 筛选菜单 | `OperatorFilterMenu` | 只接收 `open`/`value`/`options`；键盘与焦点规则跟随组件 |
| 纯模型 | `operatorFilters.ts`、`depotSummary.ts`、`dropRecords.ts`、`operatorRecognition.ts` | 不访问 React、Query、命令所有者或网络 |
| 识别/材料命令 | `model/commandOwner.ts` + `useStatisticsCommands` | 模块级单例；hook 只订阅、投影并写回解析快照 |

- 三个 `SegmentedTabPanel` 都 `keepMounted`；非当前 tab 在跑完 hooks 后返回 `null`，四路读取仍在首屏并行启动。tab 切换不重建 Query 观察者，不丢筛选、排序、菜单打开状态、掉落周期或图标缓存。
- 当前 tab 由 URL `?tab=` 决定，是深链与前进/后退的唯一来源；缺失或未知回落 `operbox`，默认值不写入查询串；切换用 `replace` 更新当前历史项。总览掉落摘要用 `statisticsTabRoute('drops')` 直达。
- 命令投影只有一份：`useStatisticsCommands()` 在工作区调用一次 `useStatisticsCommandState()`，把 `isRunning`、`activeTask`、`activeKind`、按钮文案与两个动作投影给干员/仓库面板。按钮的 loading/disabled 由命令投影与后端可用性共同派生；后端不可用时禁用并用 `UnavailableAction` 包裹，在 `aria-label` 与 tooltip 给出原因；运行态优先，按钮显示“正在执行/正在获取”。
- 解析快照写回 `gameDataKeys.resource('depot')`/`('operbox')`；工作区只订阅本域相关作用域并按 key 失效，完整接收映射见[失效总表](../../architecture/data.md#4-共享资源归属与失效端口)。
- 工作区不保存资源副本、loading 或 request id；四路 Query 的启用不依赖当前 tab。

读取失败与恢复：

| 资源 | 行为 |
| --- | --- |
| 仓库快照 | 独立错误面板，不阻塞干员/掉落；重试 `refetch` |
| 持有干员、干员目录 | 合并为干员面板错误；重试 `refetch` |
| 掉落统计 | 无数据时错误面板 + 重试；已有数据时同 key 刷新失败保留旧数据并提示。切换天数：目标周期无缓存时用同一 profile 的旧数据占位并显示“正在读取新周期...”；切换配置时不复用上一 profile 的占位，直接进入加载态；目标周期有缓存但过期时直接显示缓存并在后台重取、刷新按钮显示“正在刷新...”；已有可渲染数据但因离线暂停时显示“等待网络恢复...”；首屏离线且无数据时按空态提供“重新加载”。两种切换读取失败都自动回退最近成功周期并 toast，不闪错误面；只有首次加载失败（无可回退周期）才保留错误面板 |

筛选菜单：打开状态与当前值由面板持有，单开由共享 `openMenu` 保证；打开时聚焦当前已选项（不存在则第一项）。Base UI 负责视口碰撞、翻转与 portal；手机行尾菜单 `mobileAlign="end"`，`menuWidth` 112/128px，菜单项 44px 最小触达。`ArrowUp`/`ArrowDown` 首尾环绕，`Home`/`End` 跳转，`Escape` 关闭并归还焦点，选择后关闭并归还，外部点击或焦点移出关闭；触发器提供 `aria-haspopup`/`aria-expanded`/`aria-controls`，菜单 `role="menu"`、项 `role="menuitemradio"` 与 `aria-checked`。

纯模型：

- `operatorFilters`：`catalogSource` 取 `'remote'|'snapshot'`；远端目录不可用或为空回退识别快照；阿米娅形态共享持有状态；未拥有视图只收录识别快照确认未拥有的干员，快照未覆盖的按未知展示且不计入未拥有；未拥有视图忽略精英/潜能筛选；非已拥有视图按星级与中文名排序；快照源下职业筛选不可用（空态提示“快照目录不含职业信息”），清除筛选恢复。
- `operatorRecognition`：完整识别不占位；旧快照缺少识别目录时提示未列出的干员拥有状态未确认。
- `depotSummary`：分类按库存件数降序，件数相同保留首次出现顺序；`itemCount` 用服务端快照值；空快照返回全零。
- `dropRecords`：材料按数量、关卡按战斗次数降序，并列保留服务端键顺序；最多展示 20 种材料。

Activity：隐藏清理页面与面板 Effects（菜单弹层监听、Query 观察者），保留筛选、菜单打开状态、掉落周期与图标缓存，tab 随 URL 保留；恢复时 Query 按 `staleTime` 决定重取，菜单若仍打开会按当前 `open` 重新挂载。命令所有者不随页面生命周期重建或中止，隐藏期间继续完成并写入应用级 QueryClient，恢复后按失效 revision 补一次读取；页面不因隐藏或重挂载重复提交设备命令。真正卸载只销毁面板局部状态，tab 从 URL 恢复，缓存由应用级 QueryClient 持有。页面不使用业务 localStorage。

## 识别命令

| 命令 | 端点/任务 | 执行身份 | 完成条件 | 默认超时 |
| --- | --- | --- | --- | --- |
| 仓库识别 | `POST /agent/actions/run-task`，`command=run` + `taskConfig`（`Depot`），`waitForCompletion=true` | `run_task`（`scope=statistics`） | 同步响应成功；若带活动 Run 则等终态 `succeeded`；随后解析端点返回含 `itemCount`/`items` 的快照 | 命令 5min / Run 5min / 解析 30s |
| 干员识别 | 同上，`taskConfig`（`OperBox`） | 同上 | 同步响应成功；Run 终态成功；解析端点返回含 `operCount`/`data` 的快照（可带 `allOpers` 与 `recognition`） | 同上 |
| 材料刷新 | `POST /agent/actions/fetch-training-materials` | 无 Run（脚本入口） | 响应 `success=true`，服务端刷新材料缓存 | 5min |

约束：

- **命令绑定当前配置**：仓库/干员识别在提交命令时冻结当前 `profileId`，解析端点以同一 `profileId` 写回 `data/profiles/<uuid>/`；“继续解析”沿用提交时冻结的 `profileId`，切换配置不会把结果写入新配置。没有当前配置时命令直接拒绝，不回退到其他配置。材料刷新是游戏级数据，不接收 `profileId`。
- **命令不是 query**：`run-task`、解析与材料刷新都不进 TanStack Query，不会被自动重试或焦点重取重新提交。
- **等待不是固定延迟**：识别完成后轮询解析端点，直到返回可用快照或超时。
- **命令成功与刷新成功分开**：设备命令成功只代表可以解析；解析成功才写快照并发布失效。
- **页面不是命令所有者**：Activity 隐藏、卸载与重挂载不重建状态、不取消等待、不重新提交。

解析成功判定：`success=true` 且 `data` 是含 `itemCount:number`/`items:array`（仓库）或 `operCount:number`/`data:array`（干员）的对象；干员快照的 `allOpers`（含 `owned` 与多语言名）与 `recognition`（`complete`/`partial`）是附加字段，旧快照缺目录按 `partial` 提示，`recognition` 非 `complete` 时目录外干员按未知展示、不进未拥有视图、角标“未知”。未找到有效结果时服务端返回 422 可重试的 `AGENT_RECOGNITION_NO_RESULT` 并保留已有缓存；前端收到失败信封、旧服务端 `data:null`、坏载荷或传输失败时在超时前继续轮询。解析请求带调用方 `AbortSignal`，取消只结束本地等待，不撤销服务端解析。

所有者状态：`running`（命令或材料请求在途，含幂等回放确认）、`waiting`（命令已接受，等 Run 终态）、`parsing`（轮询解析端点）、`succeeded`/`failed`（终态）、`timed-out`/`cancelled`（本地等待结束，可能仍可继续）。

| 中断点 | `resumeMode` | 继续动作 | 重跑设备命令 |
| --- | --- | --- | --- |
| 命令超时/取消/传输失败 | `command` | 复用同一幂等键确认已有 Run；首次请求未到达时只执行一次 | 否（幂等回放） |
| Run 终态等待超时/取消 | `parse` | 按 `runId` 继续读取终态，再解析 | 否 |
| 解析超时/取消 | `parse` | 只重新轮询解析端点 | 否 |
| 材料刷新超时/取消 | `null` | 没有 Run 身份可确认；用户主动重试是新的显式操作 | 是（仅用户显式触发） |

按钮文案：`resumeMode=parse` 显示“继续解析”，`command` 显示“重新识别”，`failed` 且不可继续时恢复“识别”。所有者不自动重试任何阶段。

识别成功后的失效：

- 命令确认成功且解析完成后发布一次（`cause:'recognition'`）；命令失败、Run 失败、解析失败与超时都不发布。
- 页面把完整快照写入 `game-data` 的 `depot`/`operbox` key（写入前取消该 key 的在途读取），所有者随后发布并携带 `detail:{authoritativeSnapshot:true}`；统计页只对同时满足 `cause:'recognition'` 与该标记的发布跳过 `depot`/`operbox` 失效，避免立即重读自己刚写入的资源。写入失败时发布不带标记，统计页照常按 key 失效重取。Activity 隐藏期间完成时，恢复由失效 hook 补发一次不带标记的合成事件，四个作用域各失效一次。
- `catalog` 不跳过：干员识别成功还会发布 `catalog`（仓库识别不发布），统计页只跳过 `depot`/`operbox`，`catalog` 仍按 key 失效重取；目录重取的回退链见[前端数据层](../../architecture/data.md#23-query-key)。
- 材料刷新不触发目录重读（目录不含材料数据），其影响由 `materials` 作用域表达。

生命周期：所有者是模块级单例，寿命不跟随页面；页面重挂载时按钮仍显示进行中，不重复提交。解析成功写入应用级 QueryClient，隐藏期间完成也不丢权威快照。命令状态不写 Zustand、localStorage 或 URL；刷新后恢复的是执行控制器持久化的 Run 身份，不会自动重新发起识别。

## 回归与关联

- 命令所有者模块级单飞：Activity 隐藏/重挂载不重建、不重复提交；继续路径只确认、等待或轮询，不重新执行设备命令。
- 解析轮询：`data:null`、失败信封与坏载荷视为“尚未可用”，超时前继续；取消只结束本地等待。
- 解析成功才写 `game-data` 快照并发布失效；命令失败、Run 失败、解析失败与超时都不发布。
- 当前 tab 跟随 URL：`?tab=drops` 直接打开掉落记录，未知值回落默认 tab，选择默认 tab 时移除查询串。
- 非当前 tab 面板仍启动首屏读取（`null` 渲染）；掉落周期进入 Query key，目标周期无缓存时用同一 profile 的旧数据占位并显示“正在读取新周期...”，切换配置不复用旧 profile 占位；有缓存但过期时显示缓存并后台重取、按钮显示“正在刷新...”，失败回退最近成功周期并 toast、不闪错误面；只有首次加载失败才显示错误面板与重试。
