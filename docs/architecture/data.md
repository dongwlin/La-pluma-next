# 前端数据层

本文是配置持久化协调器、应用级 Query 缓存、只读请求契约与共享资源失效的唯一出处。配置、Query 与命令写入各有所有者，不能互相替代：草稿与 pending 归 `user-config` 协调器，只读资源归领域 Query，执行身份归 `task-execution` 控制器，跨域失效归 `resource-invalidation` 端口。

## 1. 配置持久化

`apps/web/src/features/user-config/` 的协调器是应用级非 React 对象，按配置 key 提供唯一通道。页面可卸载、Activity 可隐藏，但已接受的草稿与已入队的提交不属于某个页面实例。

| 能力 | 归属 | 不负责 |
| --- | --- | --- |
| 草稿与服务端 wire 编解码、旧格式迁移、本地草稿布局 | 域适配器 | 判断何时提交、是否已被新编辑取代 |
| revision/token、pending 标记、串行队列、去抖、重试、加载次序 | 协调器 | 字段语义、端点选择、完整提交条件 |
| 完整提交（配置 + schedule 等域内步骤） | 适配器 `commit` | 跨请求事务、服务端回滚 |
| 渲染、失败提示、成功 toast | 页面 | 再维护一份 pending/revision 状态 |

协调器不把 `saveUserConfig` 成功等同于完整持久化：一次提交写哪些端点、何时算完成由适配器决定；只有 `commit` 返回 `{ ok: true }` 才清除 pending。

### 1.1 通道与生命周期

`UserConfigCoordinator.channel(adapter)` 按 `adapter.key` 返回稳定通道。同一 key 重复注册只替换适配器实现，**不重置**草稿、revision、定时器或队列：页面真实卸载后重挂载不会重建提交队列，旧请求与新提交仍按入队顺序执行；已加载通道重挂载时 `hydrate()` 返回 `skipped`，需要重读时显式 `reload({ force: true })`。同一 key 的适配器必须同构：`pendingKey`、wire 语义与完整提交条件一致；`pendingKey` 不一致会抛契约错误，避免两份草稿协议共存。

### 1.2 revision、token 与提交时机

每次 `setDraft` 接受与当前 wire 内容不同的草稿时：`revision` 递增、生成新同步 token 写入适配器 `pendingKey`、按 `localWriteDelayMs` 安排本地写入、按适配器策略安排提交。提交前后都重新校验「revision 未变 + 内存 token 未变 + 存储标记仍是该 token」：

- 旧提交即使成功，也不能清除新草稿的标记或把新草稿标成已同步；
- 旧提交失败不覆盖新草稿的成功结果，也不把错误写进新 revision；
- 其他写入者替换标记时，本次提交不确认任何草稿。

wire 内容未变的 `setDraft` 会被跳过（默认对 `encodeDraft` 结果做 JSON 比较）；页面从表单派生草稿不会造成重复提交。

`commitDelayMs` 与 `localWriteDelayMs` 是两个独立时机：`commitDelayMs=0` 表示每次编辑立即入队，大于 0 表示提交去抖（各配置均为 300ms，只提交最后一次）；`localWriteDelayMs` 默认 0，大于 0 时只写最后一次草稿（automation 为 250ms），协调器在提交、`flush`、`dispose` 或页面卸载前强制落盘。同一 key 的提交始终在一条 Promise 队列中串行；队列中迟到的旧快照在发起请求前即被丢弃，只有最新 revision 会真正写入。

### 1.3 状态与 hooks

| 字段 | 含义 |
| --- | --- |
| `draft` / `hydrated` | 最近草稿；是否已有可用草稿（读取彻底失败为 `false`，下次 hydrate 重试） |
| `pending` | 本设备存在尚未被完整提交确认的草稿 |
| `syncState` | `idle` / `queued` / `saving` / `failed` |
| `error` | 最近同步失败原因，完整提交成功后清空 |
| `loadState` / `loadError` | `idle` / `loading` / `ready` / `failed`，表示读取与本地恢复进度 |
| `revision` / `lastSavedAt` | 每次接受新草稿递增；最近完整提交成功时间 |

`useUserConfig(adapter)` 通过 `useSyncExternalStore` 返回上述状态与 `update(draft)`、`retry()`（立即提交当前草稿并等待本次尝试）、`reload({ force })`、`channel`。`autoHydrate: false` 时不自动加载；hook 不在卸载时取消队列，也不写全局状态。

### 1.4 适配契约

适配器成员：`key`、`pendingKey`、`commitDelayMs?`、`localWriteDelayMs?`、`restoredMessage?`、`formatFailure?`、`encodeDraft`、`decodeDraft`、`readLocalDraft`、`writeLocalDraft`、`commit`、`fetch`、`fingerprint?`。

| 成员 | 要求 |
| --- | --- |
| `key` / `pendingKey` | 沿用服务端 key 与既有本地标记；同 key 适配器必须同构 |
| `encodeDraft` | 只输出持久化字段；图标、参数表单等界面字段不得进入 wire |
| `decodeDraft` | 同时承担旧值迁移与形状校验；返回 `null` 表示载荷不可用，协调器回退本地草稿 |
| `readLocalDraft` | 缺失或损坏返回 `null` 并清理损坏键，不抛出；有 pending 标记但返回 `null` 时删除标记并读服务端 |
| `writeLocalDraft` | 与服务端加载成功、接受编辑、本地回退时调用；去抖由协调器负责并保证最终落盘 |
| `commit` | **完整提交**：所有域内写入成功才返回 `ok`；失败或抛出保留 pending 与重试入口 |
| `fetch` | 响应 `signal`；只提供载荷，形状校验交给 `decodeDraft` |
| `fingerprint` | 可选；默认对 wire 做 JSON 序列化，用于跳过内容等价的编辑 |

完整提交不是跨请求事务：配置已保存而 schedule 失败时返回 `ok:false`，协调器保留 pending，重试重跑整段 `commit`，只保证不会把半完成写入当作已同步。

### 1.5 加载、刷新与外部写入

`reload()` 的优先级：

| 场景 | 行为 | 结果 |
| --- | --- | --- |
| 本设备有 pending 标记且草稿可读 | 直接采用本地草稿，不请求服务端 | `local-draft` |
| pending 标记但没有可读草稿 | 删除标记，继续读服务端 | 视服务端结果 |
| 已加载且未强制 | 不请求 | `skipped` |
| 服务端载荷可用 | 采用服务端草稿、迁移并回写本地 | `loaded` |
| 服务端失败或载荷不可用 | 回退本地草稿；都没有则不标记已加载 | `loaded`（本地）/ `failed` |
| 加载期间出现新编辑或新加载 | 丢弃本次响应 | `stale` |

- **未确认草稿优先**：`force` 也不覆盖。外部写入（如养成计划应用）前通过 `UserConfigCoordinator.settle(keys)` 排空指定 key 的已入队提交，并返回仍未确认的 `pendingKeys`；`settle` 还按 `USER_CONFIG_PENDING_KEYS` 检查未挂载页面的本地标记，不自动重试失败草稿，调用方必须按 `pendingKeys` 决定是否继续。key 与 pending 键常量由 `USER_CONFIG_KEYS`/`USER_CONFIG_PENDING_KEYS` 统一导出。
- **迟到加载不写回**：返回时校验加载序号、`AbortSignal`、revision 与 pending 标记，任一变化即 `stale`。
- **损坏草稿可回退**：单键由适配器清理；标记指向的草稿整体不可读时删除标记并读服务端。
- **读取失败会重试**：`failed` 不标记 `hydrated`，Activity 恢复或下次挂载再次尝试；服务端失败且本地有草稿时静默回退。
- **读取状态可观察**：`loadState` 从 `loading` 到 `ready`/`failed`；已有内存草稿时强制重读失败仍保持 `ready`。日常页只在 `ready` 渲染编辑器，`failed` 的重新加载走 `reload({ force: true })`。
- 页面隐藏或卸载只清理 UI Effects，不取消协调器已接受的串行提交。

### 1.6 配置适配边界

更改加载、保存或重试行为时必须保持既有 key、格式与用户数据。

| 项目 | Combat | Roguelike | Automation |
| --- | --- | --- | --- |
| 配置 key | `combat-tasks` | `roguelike-tasks` | `execution-profile-task-flow:<uuid>` |
| 本地草稿 | `combatTaskInputs`、`combatAdvancedParams`、`combatAutoFormation`、`combatCopilotSetExecutionMode`、`combatCopilotSetSelections` | `roguelikeTaskInputs`、`roguelikeAdvancedParams` | `maa-execution-profiles-v2`（按 profile UUID 分槽；旧 `maa-task-flow`/`maa-schedule` 仅首次迁移） |
| pending 键 | `combatConfigSyncPending` | `roguelikeConfigSyncPending` | `maa-execution-profiles-v2-pending:<uuid>` |
| 提交时机 | 300ms 提交去抖 | 300ms 提交去抖 | 300ms 提交去抖 + 250ms 本地写去抖 |
| 加载迁移 | `app`→`cli`；copilot raid `1`/`2`→`raid`/`both` | `advancedParams.reclamation.mode` 缺失或空值按当前主题补合法首项（沙洲遗闻 `1`、重启锚点 `16`），不单独触发保存 | 旧 task flow 参数补齐；旧本地键与旧 pending 标记迁入当前 profile |
| 完整提交 | `saveUserConfig` | `saveUserConfig` | `PUT /execution-profiles`（带 `expectedRevision`，冲突时重读后重试一次） |

- 通知配置同样使用该协调器：配置 key `notifications`、本地草稿 `notificationConfigDraft`、pending 键 `notificationConfigSyncPending`、300ms 提交去抖；模型、适配器与 API 归 settings 域，`fetch` 为 `GET /api/notifications`，`commit` 为 `PUT /api/notifications`，wire 为完整配置并保留未知扩展字段。开关与选择等离散变更立即 `flush()`，文本输入去抖并在失焦、页面隐藏或卸载时冲刷；保存失败在卡片内与固定 id toast 提供重试入口，保存成功静默，加载失败在卡片内呈现错误与“重新读取”并提供全局错误 toast。
- wire 形状：combat 为 `{taskInputs, advancedParams, autoFormation, copilotSetExecutionMode, copilotSetSelections}`；roguelike 为 `{taskInputs, advancedParams}`；automation 为当前配置的 `taskFlow` 数组（去掉 `icon`/`paramFields`，保留旧字段），作为执行配置文档的一部分提交。
- 服务端载荷只有不可恢复形状（非对象、task flow 非数组、条目缺 `id`、字段存在但类型不合法）才整份回退本地草稿；单条任务的可恢复字段缺失由归一化补齐，显式值与未知扩展字段原样保留。
- automation 的 `fingerprint` 只比较 task flow；`commit` 读取最新执行配置文档，替换当前 profile 的 `taskFlow` 后按 `expectedRevision` 保存，保存成功用响应文档写回 `execution-profiles` Query。
- 计划应用前 training 用当前 profile 调用 `settle([executionProfileTaskFlowConfigKey(profileId)])`（附带旧 `automation-tasks` pending 检查），仍有 pending 时拒绝覆盖；`automation-config` 失效到达后，页面先 `flush()` 再 `reload({force:true})`，`loaded` 采用服务端副本，`local-draft`/`stale` 保留本地并提示。
- 通知由页面通过固定 id 的 `notify` 发送：automation 使用 `automation-config-save`，设置页通知配置使用 `settings-config:notification`（保存失败/重试）与 `settings-notification-test`（测试结果），成功清除错误后关闭同 id toast；roguelike 使用 `roguelike-config-save`；combat 保留页内 `role="alert"`。协调器不直接写 `statusStore` 或通知器。
- 设置页除通知配置外不接入该协调器；MAA connection 等配置的读取令牌与草稿语义见[设置配置编辑与保存](../specs/domain/settings.md#页面与面板)，自动保存由 `useAutoSave` 在 `ConfigDraftOwner` 上防抖与冲刷，不建立第二份草稿、revision 或保存队列。

## 2. Query 缓存

Query 只保存服务端只读资源的最近一次成功结果，不拥有可写状态。

| 内容 | 唯一归属 | 与 Query 的关系 |
| --- | --- | --- |
| 客户端、默认策略、key 工厂、Provider | `shared/query/`、`app/providers/` | 本节 |
| 各域资源的 key、queryFn、启用条件与失效触发 | 资源所属 feature/微域 | 用 `defineQueryKeys` 创建，经域公开面导出 |
| 配置草稿、pending、提交队列 | `user-config` 协调器 | 不进入 Query；提交成功后再失效 |
| 运行身份、快照观察、停止与恢复 | `task-execution` 控制器 | 不进入 Query；`GET /api/runs` 由执行控制器观察、`/api/version` 由健康探针读取 |
| 跨页客户端状态（主题、连接健康、运行投影、预览偏好、面板选择） | 对应 Zustand store 或域内状态 | 不复制 Query 数据 |
| Dashboard 完整业务快照 | Dashboard 刷新协调器 + `dashboardStore` | 可读 Query，只在完整快照通过校验后原子提交 |
| 实时/历史日志、WebRTC 信令等会话 | 对应会话所有者 | 不因接入 Query 改变暂停、恢复与选择裁决 |

关键约束：同一服务端资源只有 Query 缓存一份可写真相；配置草稿不是资源缓存；Query 不接管长任务；写请求默认 `mutations.retry=false`，继续走协调器/控制器。

### 2.1 客户端与 Provider

`getQueryClient()` 懒创建并复用应用级唯一客户端，页面、Activity 或 Provider 重建都不换客户端；`createQueryClient()` 每次返回独立客户端，只用于测试或隔离环境。`QueryProvider` 在 `AppProviders` 的 `MotionConfig` 外注入，整个应用只有一个 Provider。

- 页面、领域 hook 与微域不得自行 `new QueryClient()` 或嵌套 Provider；测试隔离用 `createQueryClient()` 显式注入。
- 应用级 hook 在 `AppShell`/`AppProviders` 内运行，不在 Provider 外调用 `useQuery`。
- 页面卸载、Activity 隐藏/恢复与刷新不调用 `queryClient.clear()`；缓存按 `gcTime` 回收。
- 使用 TanStack Query 默认 query hash 与结构共享，不额外包装 key 序列化。

### 2.2 默认策略

默认值集中在 `shared/query/queryClient.ts` 的 `queryDefaultOptions`，不在调用点覆盖：

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `staleTime` | 30s | 新鲜期内 remount、Activity 恢复与重连不重复请求；过期不等于清空 |
| `gcTime` | 5min | 最后一个观察者离开后保留；Activity 隐藏会注销观察者并开始计时 |
| `refetchOnMount` | `true` | 恢复订阅时过期数据后台重取，新鲜则用缓存 |
| `refetchOnWindowFocus` | `false` | 文档重新可见不自动重取 |
| `refetchOnReconnect` | `true` | 网络恢复重取过期资源并继续被暂停的读取 |
| `retry` | `shouldRetryQuery` | 最多 2 次重试（共 3 次尝试），只重试可恢复失败 |
| `retryDelay` | 500ms 指数退避 | 单次等待上限 4s |
| `networkMode` | `online` | 离线暂停，恢复后继续 |
| `mutations.retry` | `false` | 写请求不自动重试 |

重试分类与只读请求契约一致：`transport` 重试；`api && retryable` 重试；`contract`、`api && !retryable`、未知错误不重试；`AbortError` 不计失败也不重试。

说明：

- TanStack Query 的“窗口焦点”实际监听文档可见性；切换应用内 tab 不产生该事件。Activity 隐藏会清理 Effects，Query 观察者注销，因此 `refetchOnWindowFocus:false` 只避免浏览器切回时自动重取仍挂载的查询。
- Activity 隐藏/恢复与页面卸载对 Query 订阅等价：隐藏清理观察者，缓存从最后一个观察者离开时按 `gcTime` 计时；显示后重新订阅，新鲜直接用、过期后台重取、已回收重新加载。
- 网络在线状态来自 `navigator.onLine`，不代表本地后端可用；后端健康由 runtime-status 监测。
- 资源可在自己的 `useQuery` 覆盖 `staleTime`，但须在所属域说明理由，不得改全局默认值。
- 轮询资源必须显式设置 `refetchInterval` 与可见性/暂停条件；需要最新值的流程（Dashboard 强制刷新、计划生成前重读 queue）用 `staleTime:0` 的 `fetchQuery` 或显式 `refetch`。

### 2.3 Query key

所有资源 key 为 `[domain, resource, ...params]`：`domain` 与 feature/微域标识一致，是域级失效作用域；`resource` 是稳定语义名（如 `depot`、`queue`、`version`），不用函数名、端点路径或页面名；`params` 按固定顺序展开，缺失值统一为 `null` 或省略。

```ts
import { defineQueryKeys } from '@/shared/query'

export const statisticsKeys = defineQueryKeys('statistics')

statisticsKeys.all                 // ['statistics']
statisticsKeys.resource('drops')   // ['statistics','drops']
statisticsKeys.query('drops', 7)   // ['statistics','drops',7]
```

key 只放服务端资源身份：筛选/排序等影响响应的输入放 `params`，展开、选中、弹层、分页游标等纯 UI 状态不进入 key；`domain`/`resource` 必须唯一归属一个域，同名资源在两个域各建缓存属于两个真相。

当前主要缓存身份与覆盖（完整清单以各域 key 定义为准；未列出的沿用默认值）：

| 资源 / query 定义 | 缓存身份 | 覆盖或说明 |
| --- | --- | --- |
| 执行配置文档 `executionProfilesQueryOptions()` | `['execution-profiles','document']` | 全局唯一，顶栏切换器、自动化与设置页共用；写成功后 `setQueryData` 权威文档 |
| 仓库 `depotQueryOptions(profileId)` | `['game-data','depot',profileId]` | 默认；保留 `null` 空快照；无当前配置时不启用 |
| 持有干员 `operBoxQueryOptions(profileId)` | `['game-data','operbox',profileId]` | 默认；保留 `null`；可带识别目录与 `recognition` 概要 |
| 干员目录 `operatorCatalogQueryOptions(profileId)` / `...WithSourceQueryOptions(profileId)` | `['game-data','catalog',profileId]` | 共用 key，值为 `{operators,source}`；远端失败或为空回退同一 profile 的 operbox 快照 `allOpers`，快照未命中才单次 `fetchQuery`（`retry:false`）；服务端目录来自资源 `battle_data.json`，缺失/损坏时不伪造内置目录，资源重载后缓存失效 |
| 掉落 `dropStatisticsQueryOptions(profileId, days)` | `['statistics','drops',profileId,days]` | `placeholderData` 只复用同一 profile 的旧值；切换 profile 立即回到加载态 |
| 今日掉落 / 今日开放关卡 | `['statistics','today-drops',profileId]`、`['statistics','open-stages',profileId]` | 默认；总览协调读取时强制新鲜且不重试 |
| 队列 `trainingQueueQueryOptions(profileId)` | `['training','queue',profileId]` | 默认；计划所有者的权威重读用 `staleTime:0` |
| 候选 `trainingCandidatesQueryOptions(profileId, filters)` | `['training','candidates',profileId,status,rarity,needsElite2]` | `rarity` 缺省 `null`、`needsElite2` 缺省 `false`；`recognition` 不进 key |
| 计数 `trainingStatusCountsQueryOptions(profileId, filters)` | `['training','counts',profileId,rarity,needsElite2]` | 同上；`placeholderData` 只复用同一 profile 的旧值 + 结构共享 |
| connection / 实例选项 / 资源源 | `['settings','maa-config',profile]`、`['settings','maa-instance-options',profile]`、`['settings','resource-source']` | 面板不可见时 `enabled:false`；资源源保存成功后主动重取 |
| 个人名片 | `['settings','identity']` | 默认；自动保存成功后刷新侧栏名片 |
| 实时预览默认配置 | `['settings','preview']` | 默认；自动保存 |
| 版本 | `['settings','version']` | 默认 |
| 作业搜索 / 关卡目录 / 悖论搜索 | `['combat','copilot-search',...]`、`['combat','copilot-stages']`、`['combat','paradox-search',name]` | 显式搜索 `staleTime:0`；目录 30 分钟新鲜期，打开发现时按需读取 |
| 单作业 / 作业集 / 作业集计划 | `['combat','copilot',id]`、`['combat','copilot-set',id]`、`['combat','copilot-set-plan',id,raid,profileId]` | 强制预览读 `staleTime:0`；计划读取带当前 profileId，进度按 profile/set 存服务端；重置进度后按 id 前缀失效 |
| 活动 / schedule 投影 | `['automation','activity',profileId,clientType ?? 'profile']`、`['automation','schedule-execution']` | 活动不硬编码 `Official`，目前只由总览快照消费；活动载荷不含完成进度字段；`schedule-execution` 是进程级全局键，请求不带 `profileId`，消费方按自身配置过滤 |
| 完整快照 | `['dashboard','snapshot',profileId]` | `staleTime:0`、`gcTime:0`、`retry:false`；五路领域读取同样强制新鲜且不重试；持久化缓存记录 profileId，切换时清空 |
| 预览服务状态 | `['device-mirror','webrtc-status']` | 保留 key，当前无独立观察者 |

实时/历史日志不建 Query key；WebRTC 信令、设备发现/连接测试、配置草稿与执行命令同样不进入 Query。

### 2.4 失效

失效是写入成功后的显式动作，不由页面 remount 或 Activity 显示自动触发。

```ts
await queryClient.invalidateQueries({ queryKey: statisticsKeys.resource('drops') })
```

1. **精确优先**：能定位资源时用 `keys.resource(...)`，不用 `keys.all` 或 `queryClient.clear()`。
2. **写成功后失效**：失败保留旧缓存；部分成功的域只失效已确认资源并保留 pending 草稿。
3. **跨域影响走领域端口**：识别、应用计划、资源更新由 `resource-invalidation` 协调，Query 层不加全局失效总线或页面间轮询。
4. **失效失败不阻塞写入**：重取失败保留旧数据，页面需区分“旧数据 + 重取失败”和“从未加载”。
5. **不写入部分快照**：只有权威完整资源才允许 `setQueryData`；唯一例外是养成队列命令在写入成功、写后刷新失败时写入的本地 fallback，必须带 `uncertain` 标记与已知 revision，下次权威读取清除（见[养成队列命令](../specs/domain/training.md#队列命令)）。计划应用返回的 `scheduleSync`/同步失败诊断由服务端真实状态决定，客户端不把 HTTP 成功当成已同步。

### 2.5 Activity 与重连

| 事件 | Query 行为 | 页面责任 |
| --- | --- | --- |
| Activity 隐藏 | 清理 Effects、观察者注销；缓存保留并开始 `gcTime` 计时；`queryFn` 使用 `signal` 时在途读取被取消并保留上一份数据 | 不假设隐藏期间观察者仍存活 |
| Activity 显示 | 重新订阅；新鲜用缓存、过期后台重取、已回收重载 | 需要最新值显式 `refetch` |
| 文档隐藏/可见 | `refetchOnWindowFocus:false`，不自动重取 | 实时会话按各自可见性规则暂停/恢复 |
| 真正卸载后重挂载 | 观察者注销，缓存保留到 `gcTime` | 不在 cleanup 清空 queryClient 或删除其他页面 key |
| 浏览器刷新 | 内存缓存丢失；Dashboard 持久化快照按自身规则恢复 | 保持各页现有首屏行为 |
| 离线/恢复 | 离线暂停，恢复后重取过期资源 | 连接健康仍由 runtime-status 展示 |
| 调用方取消 | `AbortError` 不重试、不记失败 | 只在真正失败时展示错误 |

### 2.6 新增资源

```ts
const resourceQueryOptions = (profileId: string) => queryOptions({
  queryKey: keys.query('resource', profileId),
  queryFn: async ({ signal }) => unwrapApiResponse<Payload>(await getResource(profileId, signal)),
})
```

- `queryFn` 必须把 Query 的 `signal` 传到 `fetch`；接入后由 Query 的 signal、取消与 revert 裁决竞态，不在页面另建 request id/generation guard。
- `enabled` 只表达“当前是否应读取”，不替代权限、写入协调或运行状态。
- 配置提交与执行命令继续用协调器和控制器，不新增 Query mutation 作为第二写入路径。
- 新资源须覆盖：同 key 共享缓存、失效范围、失败保留旧数据、Activity 隐藏/恢复与真正 remount。

## 3. 只读请求与取消

`shared/api/apiClient.ts` 的 `apiClient` 基于 `openapi-fetch` 与生成契约 `shared/api/openapi.d.ts`，提供 `GET`/`POST`/`PUT`/`DELETE`：路径、路径/查询参数、请求体与成功载荷类型受 OpenAPI 约束，并沿用 `fetchWithAuth` 的鉴权与取消语义。响应统一包装为 `{success:true,data,meta}`（空响应体为 `data:null`），非 2xx 的 RFC 9457 problem+json 与坏 JSON 包装为带 `errorInfo` 的失败结果；`shared/api/readApi.ts` 的 `ApiRequestError`、`apiFailureResponse` 与 `unwrapApiResponse` 供领域适配器和 Query 统一失败形状。`shared/api` 不承载业务端点，端点选择、wire 载荷解析与领域校验归各域 `features/<domain>/api/`；`pnpm generate:api` 从运行中的 `GET /api/openapi.json` 重新生成契约。截图二进制与 WebRTC 信令等不在 OpenAPI JSON 契约内的请求保留 `fetchWithAuth` 原始调用。

本契约只覆盖只读资源读取（`GET` 与返回资源快照的读取函数）。执行命令、停止、配置提交、通知保存、截图等写操作不在范围内；运行快照由执行控制器观察，`/api/version` 由健康探针读取。

| 入口 | 成功 | 失败 | 取消 |
| --- | --- | --- | --- |
| `apiClient` | 2xx 包装为 `{success:true,data,meta}` | 非 2xx/坏 JSON 包装为 `{success:false,error,message,errorInfo}` | 抛出原始 `AbortError` |
| `parseJsonResponse` | 原始响应解析为 `{success:true,data,meta}` | 非 2xx/坏 JSON 解析为 `{success:false,error,message,errorInfo}` | 响应体读取错误原样抛出 |
| `apiFailureResponse` | 不适用 | 由 `ApiRequestError` 构造 `{success:false,errorInfo}` | 不适用 |
| `unwrapApiResponse` | 返回 `data` | 抛出 `ApiRequestError`（`kind`/`code`/`status`/`retryable`） | 不适用 |

失败分类：

| `kind` | 触发 | `code` | `retryable` |
| --- | --- | --- | --- |
| `api` | 非 2xx problem+json；或领域适配器识别的 API 失败 | 服务端 `code`，否则 `HTTP_<status>` | 服务端 `retryable`；非 2xx 缺省按 `status>=500` |
| `contract` | 2xx 坏 JSON 或领域载荷校验拒绝 | `INVALID_API_RESPONSE` / `INVALID_DOMAIN_PAYLOAD` | `false` |
| `transport` | 没拿到 HTTP 响应（断网、连接失败、响应体读取失败） | `NETWORK_ERROR` | `true` |
| 取消 | `signal.aborted` 或 `fetch` 抛 `AbortError` | 不产生 `errorInfo` | 不适用 |

规则：

- 错误响应当失败，不当成功数据；2xx 合法的裸资源统一包装为成功结果，不再按旧 `{success,data}` 信封解包。
- 非 2xx 一律按 problem+json 失败处理，HTTP 状态优先；空 2xx 响应体成功且 `data` 为 `null`。
- 载荷校验属于领域：只校验本域必需字段，允许既有空值和旧形状（仓库/设备状态 `null`、旧版掉落记录数组、缺少 `dailyTrend` 的统计），但不接受明显错误类型。
- 取消不展示为失败；`fetchWithAuth` 也不能把取消改写成“无法连接后端服务”。

取消读取、停止后台运行、取消本地观察、撤销 mutation 是四件事：读取 `signal` 不得接到停止端点，也不用于判断服务端是否仍在执行；页面隐藏只取消本地读取；提交的 `AbortSignal` 只表示不再等待响应，不表示撤销已发出的写入；当前协议没有 mutation 撤销。

### 3.1 只读端点与校验

所有函数保留原位置参数，只在末尾追加 `signal?: AbortSignal`。账户级读取在既有筛选参数之后、`signal` 之前接收 `profileId`，并以查询参数 `profileId=` 传给 Go API；省略时服务端解析 active profile。游戏级读取（`/api/data/operators`）不接收 `profileId`；`/api/training/operators` 可携带 `profileId` 读取该配置的识别快照。

| 域 | 端点 | 载荷校验要点 |
| --- | --- | --- |
| game-data | `GET /api/data/depot?profileId=`、`/operbox?profileId=`、`/operators` | 快照在无数据时适配为 `null` 或 `items`/`data` 对象；`allOpers`、`operTotal`、`recognition` 可选；目录为数组且全局，缺失/损坏时为空数组并回退 OperBox 快照或空态 |
| statistics | `GET /api/data/drops?profileId=&from=&to=`、`/drops/stats?groupBy=&from=&to=&profileId=`、`/stages/open?profileId=` | 今日按开放关卡返回的 gameDate 查询；统计适配 `total` 四数值、`items`/`stages`、`dailyTrend`；开放关卡为 `open`/`closed` 数组 |
| training | `GET /api/training/operators?status=&profileId=`、`/training/queue?profileId=`、`POST /training/sync?profileId=` | 前者为 `operators` 数组与 `recognition`；队列为 `queue` 数组与 `revision`/`flowSync`（按绑定任务真实计算）；`sync` 返回同步结果并更新 `flowSync` |
| automation | `GET /api/data/activity?profileId=`、`/api/runs?state=active|terminal` | 活动适配 `status`/`clientType`/`available`/`message`/`stages`/`failure`；调度执行投影由活动/终态 Run 派生 |
| settings | `GET /api/version`、`/api/device`、`/api/maintenance/diagnostics`、`/api/config/maintenance`、`/api/profiles` | 版本/设备/诊断组合为版本与核心状态；连接与实例来自 active profile；资源源来自维护文档 |
| logs | `GET /api/logs?limit=&runId=`、`/api/runs?limit=50` | 实时/历史均为 `{items,nextCursor}`；历史文件列表由 Run 列表合成，内容按 runId 读日志 |
| combat | `GET /api/copilots?document=&level=&operator=&orderBy=&page=&limit=`、`/api/copilots/:id`、`/api/copilots/stages`、`/api/copilot-sets/:id?raid=&profileId=`、`POST /api/copilot-sets/:id/reset-progress?profileId=`、`POST /api/copilots/import` | `copilots`/内容/`items`/`entries` 对象；关卡目录为数组；导入返回受管路径；重置返回 `{setId, profileId}` |
| device-mirror | `GET /api/device/preview`、`/api/device/screenshot?source=preview`、`POST /api/device/preview/sessions`、`DELETE /api/device/preview/sessions/{sessionId}` | 预览状态为对象；截图为 PNG 二进制；会话建立/关闭为 JSON |

设备对账/连接测试、识别命令与截图是显式命令或动作，不建立 Query，也不自动重试；识别结果读取才进入只读 Query。图标与头像 helper 只构造同源 `/game-assets` URL，带 `?v=<epoch>`，由浏览器缓存，不进入 Query；epoch 存 `laPlumaItemIconVersion`，资源更新成功后推进。

### 3.2 兼容边界

- `parseJsonResponse` 只处理 2xx 裸资源与 RFC 9457 problem+json，不再解包旧 `{success,data}` 信封。
- `ApiResponse` 形状、领域端点函数名与位置参数不变；`errorInfo.kind`/`status` 由解析层和领域适配器填充。
- `game-data` 迁域后函数签名、端点与校验不变，statistics/training 不再转发共享读取。
- `fetchWithAuth` 按结构判断 `AbortError`，不要求 `instanceof Error`，避免 `DOMException` 被改写成连接失败。
- 配置 key/格式、执行协议与存储保持兼容；取消与领域校验是读取端要求。

## 4. 共享资源归属与失效端口

| 内容 | 唯一归属 | 说明 |
| --- | --- | --- |
| 仓库、持有干员、干员目录的端点、类型与 key | `game-data` | 非页面微域；`shared/api` 不新增业务端点 |
| 图标/头像 URL 与缓存 epoch | `game-data` | 纯 URL 构造，不发请求、不进 Query；epoch 持久化并在资源更新后推进 |
| 跨域失效发布/订阅 | `resource-invalidation` | 只传作用域，不持有资源数据 |
| 养成队列、设置、计划 | `training` | 写入与领域语义归 training；材料刷新命令编排归 statistics |
| 掉落、今日掉落、开放关卡、识别/材料命令 | `statistics` | 只读掉落/关卡供 Dashboard 使用 |
| 预览会话、截图快照与基础设施 | `device-mirror` | 快照轮询与预览会话在 Activity 之外，不进 Query |
| Query 客户端与默认策略 | `shared/query` | 见第 2 节 |

关键约束：

- 一个共享资源只有一份 API/类型/key 归属；页面不得声明同义端点或手写 key。
- `game-data` 只收跨页面共享读取，不是通用后端层；掉落、关卡、队列与计划仍归各自领域。
- 失效端口不是 Query 总线：不保存资源、不自动重取，订阅者自行决定刷新范围。
- 不在 Query 与页面状态中维护同一资源的双份可写真相：统计页由 Query 持有缓存；training 的队列/候选/计数由领域 Query 与串行命令持有，设置与计划由模块级所有者持有；Dashboard 五路资源各留领域 Query，`dashboardStore` 只是展示与持久化投影。

`game-data` 核心公开面（完整导出以 `features/game-data/index.ts` 为准）：`depotQueryOptions`、`operBoxQueryOptions`、`operatorCatalogQueryOptions`、`operatorCatalogWithSourceQueryOptions`、`gameDataKeys`、`getDepotData`、`getOperBoxData`、`getAllOperators`、`getItemIconUrl`、`getOperatorAvatarUrl`、`useItemIconCacheVersion`、`invalidateItemIconCache`。

依赖方向：`training`/`statistics` 经 `game-data` 读取共享资源；`statistics → training` 单向使用队列与材料命令，是“使用另一个领域的命令”，不是第二份共享资源；护栏以功能域依赖无环为准，不要求页面域零 import。

### 4.1 失效端口

```ts
import { publishResourceInvalidation, useResourceInvalidation } from '@/features/resource-invalidation'

publishResourceInvalidation({
  resources: ['depot', 'materials', 'training-queue', 'dashboard-snapshot'],
  cause: 'recognition',
})
```

| 能力 | 行为 |
| --- | --- |
| `publishResourceInvalidation` | 写入确认成功后发布；空列表忽略；重复作用域合并；同步通知当前订阅者 |
| `subscribeResourceInvalidation` | 注册监听器，返回注销函数；监听器异常不影响其他订阅者 |
| `getResourceInvalidationRevision` | 返回作用域内最近发布序号，用于判断隐藏期间是否错过 |
| `useResourceInvalidation` | Effect 内订阅；隐藏/卸载注销；恢复时若期间有发布，补发一次 `cause:'activity-resume'` 合成事件，首次挂载不补发 |

作用域：`depot`、`operbox`、`catalog`、`materials`、`training-queue`、`training-plan`、`automation-config`、`automation-schedule`、`drops`、`open-stages`、`dashboard-snapshot`、`profile`。

规则：

1. **写成功后才发布**；部分失败只发布已确认作用域。
2. **精确列举**：不用 `dashboard-snapshot` 代替领域作用域；发布者同时列出直接资源与需要完整刷新的聚合入口。
3. **不携带资源数据**：端口只表达“哪些资源已变化”，`detail` 只用于提示，订阅者自行校验。
4. **订阅者不轮询**：挂载时首屏读取与既有定时刷新不变，端口只在写入完成后补一次刷新。
5. **Dashboard 仍原子提交**：只订阅 `dashboard-snapshot`，收到后刷新完整快照；五路全部有效才提交，单路失败保留旧快照。

### 4.2 触发与影响映射

| 触发 | 应发布作用域 | 发布方 |
| --- | --- | --- |
| 仓库识别成功并解析完成 | `depot`、`materials`、`training-queue`、`dashboard-snapshot` | statistics 识别命令 |
| 干员识别成功并解析完成 | `operbox`、`catalog`、`materials`、`training-queue`、`dashboard-snapshot` | statistics 识别命令 |
| 材料刷新成功 | `materials`、`training-queue`、`dashboard-snapshot` | statistics 材料命令 |
| 队列增删/排序/撤销成功 | `training-queue`、`materials`、`training-plan`、`dashboard-snapshot`；任务流程确认 synced 时加 `automation-config`（自动同步不改写计划定时，不发布 `automation-schedule`） | 养成队列命令 |
| 养成设置保存成功 | `training-plan` | training 设置所有者 |
| 应用养成计划成功 | `automation-config`、`automation-schedule`、`dashboard-snapshot` | training 计划所有者（服务端返回 `scheduleSync` 并做计划定时对账） |
| 资源/热更新成功 | `catalog`、`materials`、`training-plan`、`dashboard-snapshot` | settings 更新所有者 |
| 切换当前执行配置成功 | `profile` | execution-profiles 命令（带 `cause:'profile-switch'` 与 `detail.profileId`） |

`detail` 可选，接收方不得依赖未声明字段；`detail.source='training-queue-command'`/`'training-settings-owner'` 用于本页忽略自己的发布。core 更新与渠道切换同时同步资源并推进图标 epoch；失败、取消与参数校验失败不发布。

### 4.3 各页面接收

| 页面 | 订阅作用域 | 最小动作 |
| --- | --- | --- |
| 养成 | `depot`、`operbox`、`catalog`、`materials`、`training-queue`、`training-plan` | 计划前提变化时作废本地预览；仓库/材料/外部队列变化时重读队列；共享资源变化时失效 `candidates`/`counts`；队列失效不重取候选；忽略本页自发布 |
| 自动化 | `automation-config`、`automation-schedule` | 等通道空闲后 `reload({force:true})`；pending 失败草稿保留本地并提示；采用服务端副本时保留本设备独有的禁用时间点 |
| 总览 | `dashboard-snapshot` | 完整快照刷新（`force`），五项全部有效才提交，单路失败保留旧快照与 `lastUpdate`；当前配置变化时先清空旧 profile 的持久化快照 |
| 统计 | `depot`、`operbox`、`catalog`、`drops` | 按作用域失效对应资源；识别快照由命令所有者写入发起命令时冻结的 profile 的 Query key 并发布，“继续解析”沿用同一 profile |
| 设置 | `profile` | 连接/实例选项读取 `/api/profiles` 的 active/指定 profile，写入 `PUT /api/profiles/{id}`；资源源从维护配置文档读取；切换后重建草稿所有者 |

Activity 隐藏会清理订阅 Effect，恢复时补发一次合成事件；真正卸载后重挂载由首屏读取负责，不重放历史事件。

## 5. 改动核对

配置通道、各域页面接线、Query 默认策略、Provider 重建、Activity 生命周期、失效映射与识别/队列/计划命令均在浏览器与真实链路中人工核对；传输层目前没有自动测试。完整检查使用仓库根目录的 `pnpm verify`。
