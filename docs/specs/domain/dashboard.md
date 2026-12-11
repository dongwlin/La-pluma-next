# 总览

本域拥有总览页的区域组合、完整业务快照协调与设备采样投影。

## 页面与面板

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳、首屏门禁、唯一刷新调度 | `pages/dashboard/Dashboard.tsx` | 未加载时返回完整骨架；只调用一次 `useDashboardSnapshotRefresh` |
| 区域组合与导航回调 | `DashboardWorkspace` | 创建“打开自动化/养成/数据”三个回调；工作区只持有一份导航函数 |
| 设备采样投影 | `DashboardDeviceSampleProjection` | 只调用一次 `useDashboardDeviceStats` 并返回 `null`，每 5s 的样本变化不推动兄弟区域重渲染 |
| 连接通知 | `DashboardConnectionNotice` | 只在 `offline`/`unavailable` 发送固定 id `dashboard-connection` 的常驻 toast；离线不带 action，不可用时附“重试连接”（复用完整快照协调器）；组件返回 `null` |
| 流程区域与今日流程卡 | `DashboardFlowSection`、`DashboardFlowPanel` | 网格测量、预览壳与执行入口；预览入口始终挂载 |
| 设备/摘要区域 | `DashboardDeviceSection`、`DashboardSummarySection` | 设备区只订阅 `deviceStats` 与 `temperatureHistory`；摘要按卡片分别订阅自己的切片 |
| 展示计算 | `model/flowView.ts`、`model/activityView.ts`、`model/deviceView.ts` | 纯函数，不访问 React、Query、store 或网络 |

订阅隔离的验收依据：

- **刷新只有一个调度**：`Dashboard` 调用一次 `useDashboardSnapshotRefresh()`，流程卡与连接通知经 prop 复用同一协调器，区域不建计时器或第二套读取。
- **采样投影只有一个实例**：投影组件返回 `null`，Query 数据变化只重渲染该空组件。
- **执行只有一个订阅**：只有 `DashboardFlowPanel` 经 `useDashboardFlowActions` 调用 `useDashboardExecution`。本页发起的 run 记录当前 `profileId`，只有该配置仍是当前配置时才作为本页执行展示与停止。
- **摘要按卡片订阅**：养成摘要与掉落摘要各自重渲染，摘要区域自身不订阅。
- **连接健康只影响通知与流程操作**：通知组件返回 `null`，不改变页面布局。
- 启动 loading、启动反馈 toast、连接通知、设备样本、摘要更新分别只影响对应区域；页面不整体订阅执行结果。

今日流程入口：校验在线/后端可用 → `loadUserConfig('automation-tasks')` → 空流程时提示并导航自动化 → 经控制器提交 `run_daily_flow`（`scope:'dashboard'`，`waitForCompletion=false`）。启动成功后才 `refreshDashboard()`；设备忙或提交在途时禁用，同一时刻只允许一次提交。`quickStartLoading` 只存在于流程区域，启动结果经 `notify(...,{id:EXECUTION_NOTICE_ID})` 提示，不写 store、Query 或 localStorage。

展示规则：

- `buildDashboardFlowView`：`phase` 为 `running`/`waiting` 时 `isRunning`；启动 loading、设备忙或后端不可用时禁用；标题按“检查中 → 不可用 → loading → waiting/running/occupied/unknown/idle”回退；`waiting` 的主按钮为“等待继续”，运行为“正在运行”，否则“开始”。
- `getUsageTone`：`null` 或 `<75` 为 normal，`>=75` warning，`>=90` danger。
- `buildTemperatureSeries`：空历史返回 `null`；单点复制为水平线；稳定区间（最大−最小 `<0.1`）增加 ±1 余量；“近 N 秒”至少显示 5 秒。

| 状态 | Activity 隐藏/恢复 | 真正卸载/刷新 |
| --- | --- | --- |
| 完整快照与 `lastRefreshAttemptAt` | 清理刷新计时器与失效订阅；在途协调读取继续并原子提交 | 从 `la-pluma-dashboard-cache` v1 恢复，再按 5 分钟规则刷新 |
| 启动 loading | 保留 | 重置 |
| 启动反馈 toast | 保留，不随 Activity 清除 | 由通知器计时与替换 |
| 执行订阅与终态提示 | 观察者重建，控制器继续观察，不发送停止 | 按持久化身份恢复，不重新提交 |
| 连接通知 | 隐藏时 dismiss；恢复且仍不可用时重新提示 | 重挂载按当前连接状态重新提示 |
| 设备采样与温度历史 | 观察者注销、计时器清理；恢复立即采样一次，缓存回放不重复追加温度点 | 新 Query 立即读取；温度历史随完整快照恢复 |
| 预览会话 | 仅解除总览视频绑定，应用级会话与截图采样保持 | 按持久化偏好恢复模式 |

## 完整快照与设备采样

| 内容 | 所有者 |
| --- | --- |
| 当前活动、定时执行状态 | `automation/activity`、`automation/schedule-execution` |
| 养成队列 | `training/queue`，与养成页共享 |
| 今日掉落、今日开放关卡 | `statistics/today-drops`、`statistics/open-stages` |
| 完整快照读取与原子提交 | `features/dashboard/model/queries.ts`、`snapshotRefresher` |
| 快照形状与掉落摘要 | `model/snapshot.ts`、`model/dropSummary.ts`（纯函数） |
| 展示投影与持久化缓存 | `dashboardStore`，`la-pluma-dashboard-cache` v1 |
| 设备采样 | `device-mirror/device-stats`，5s 轮询，独立失败策略 |

约束：完整快照不是五个可独立展示的资源块，不允许五个 `useQuery` 各自写 `dashboardStore`；`dashboard/snapshot` 只用于协调读取，不承担展示或持久化；设备采样与业务快照相互独立，采样失败不影响业务快照，业务刷新失败也不清除最新样本。

### 五路读取与归一

`readDashboardSnapshot` 并发读取：`getActivity(profileId, undefined, signal)`（不传 `clientType`，由服务端按该配置连接解析）、`getScheduleExecutionStatus`、`getTrainingQueue(profileId, signal)`、`getTodayDrops(profileId, signal)`、`getOpenTodayStages(profileId, signal)`。五路都绑定协调读取传入的当前 `profileId`，与完整快照 key 一致；协调读取每次强制取最新值并关闭自动重试；单路失败由下个周期或失效入口重试。

`normalizeDashboardSnapshot`：

- activity 必须通过 `normalizeActivityPayload`：`status` 为 active/none/unavailable/stale，`clientType`、`available`、`message`、可空代号/名称/来源/时间戳、`stages`、`failure`、可选 `completion` 按 DTO 校验；旧 `isActive`/`tip`/`description` 不参与投影。
- schedule execution 必须是对象；`isRunning`/`running`/`executing` 归一为运行态，`lastResult`/`result`/`lastMessage` 走既有摘要格式化。
- training queue 接受数组或 `{queue}`；drops 接受数组或 `{records}`；open-today 必须是 `{open,closed}`，两组均为 `{stage,name}` 数组（每组最多 100 项）。
- 掉落摘要由 `buildDropSummary` 合并当日逐条记录：`recent` 仍按关卡聚合（最多 3 个关卡）用于缓存兼容；`items` 跨关卡按 `itemId`（缺失时按名称）累加并按数量倒序，卡片只显示 `items`，单行溢出只保留完整物品并以“、…”结尾；`count` 仍是逐条记录数。
- open-today 的 `gameDate`（`YYYY-MM-DD`）、`clientType` 与 `weekday` 描述服务端判定所用游戏日：`weekday` 是服务区时区、每日 04:00 日界之后的星期，不是浏览器日历星期。资源收集全开放期间服务端把资源本全部投影为开放，`closed` 为空；前端不区分全开放与周表开放。
- 任一载荷缺失、形状不符或 completion 越界时返回 `null`，协调器不提交部分结果。

活动卡 phase：

| phase | 条件 | 展示 |
| --- | --- | --- |
| `loading` | 无快照且在刷新；或旧 v1 摘要缺 `status` 且未失败 | 真实刷新文案 |
| `active` | `status=active` 且最近刷新成功 | 名称/代号、右侧时间窗口、地区、来源、更新时间 |
| `none` | `status=none` 且最近刷新成功 | “暂无当前刷关活动” |
| `unavailable` | `status=unavailable`，或首轮失败且无旧快照 | 失败原因 |
| `stale` | `status=stale`，或最近刷新失败但有旧快照 | 保留旧活动与时间窗口，显示失败原因与上次成功时间 |

当前活动卡只读，页面唯一执行入口是“开始”，活动区不提供卡内重试。存在活动 run 时，流程卡额外列出 Run 快照 `activeRuns` 的并发执行：按 Run 的 `profileId` 显示配置名（链式执行回退到逐配置名称），当前配置的条目高亮；其它配置的 run 不拦截本配置启动，同设备冲突由服务端租约返回 409。

### 原子提交与失败策略

`dashboardSnapshotRefresher` 是模块级单例：

1. **单飞**：同一时刻只有一个协调读取，非 `force` 调用复用同一 promise。
2. **force 补一次**：在途读取结束后再补一次，覆盖读取期间收到失效的情况。
3. **探针不否决快照**：后端探针与五路并发，失败只影响连接健康展示。
4. **离线上报尝试**：浏览器离线时不发业务请求，但仍记录尝试并结束刷新。
5. **原子提交**：只有完整快照才 `finishRefresh(attemptedAt, snapshot)`；失败调用 `finishRefresh(attemptedAt, undefined, message)`，保留旧业务值、旧 `lastUpdate` 与持久化缓存，只更新 `lastRefreshAttemptAt` 与运行期 `lastRefreshError`。
6. **预期失败静默**：`ApiRequestError` 与取消不写控制台错误，失败原因经 `lastRefreshError` 交给活动卡；只有未知异常记录。

`dashboardStore` 执行第二道形状校验，非法快照不覆盖缓存；完整提交时合并当前设备样本与温度历史，并写入 `la-pluma-dashboard-cache` v1。

### 设备采样

- `useDeviceStatsSample` 是页面观察入口：周期采样、挂载时立即重读、不叠加默认重试；`deviceStatsQueryOptions` 把 Query 的 `signal` 传给 `/agent/device-stats`。
- 采样失败静默保留上一份成功数据；`data:null` 不覆盖旧样本；非法字段（百分比越界、非有限数值、形状错误）由 `dashboardStore.updateDeviceStats` 拒绝。
- 每次新的成功采样追加一个温度点（依赖 `dataUpdatedAt`，数值相同也不丢点），最多 36 个；同一份缓存样本在 Activity 恢复重跑 Effect 时按 `dataUpdatedAt` 与对象身份去重，不重复追加。
- `lastDeviceSampleAt` 只在运行期 store，不进入持久化；页面刷新后从持久化快照恢复旧温度历史并由新采样继续追加。
- Activity 隐藏/卸载注销观察者并清理 5s 计时器；恢复时 `refetchOnMount:'always'` 立即采样一次，再只建一个周期计时器；文档隐藏暂停后台轮询。
- 设备采样不参与完整快照有效性，也不在 `dashboardStore` 维护第二份可写资源。

### 刷新调度、失效与恢复

`useDashboardSnapshotRefresh` 是页面唯一同步入口：

- 首屏无缓存、距 `lastRefreshAttemptAt` 满 5 分钟，或恢复的 v1 活动摘要缺 `status` 时刷新，否则只安排下一轮；刷新完成后串行安排下一轮。
- 订阅 `dashboard-snapshot` 作用域：计划应用、识别完成、队列变更、资源/热更新等发布会触发 `force` 刷新。
- Activity 隐藏时清理计时器与订阅；恢复时若有发布，`useResourceInvalidation` 补发 `activity-resume` 并刷新一次；真正卸载后按首屏/新鲜度规则重读。
- 网络恢复 `force` 刷新；在途读取不因 Activity 隐藏中止，结果仍写入 store。
- 预览：`DashboardPreviewEntry` 始终渲染在流程网格的预览壳内，不按 loading、执行阶段、连接健康或样本条件卸载；宽屏列宽默认值只由 CSS fallback 提供，`useDashboardFlowLayout` 只在测量成功后写入 inline `--dashboard-flow-columns`。预览会话归 `device-mirror`，总览经 `usePreviewSession`/`usePreviewSnapshot` 消费共享视频流与截图。

### 缓存边界

| 数据 | 位置 | 生命周期 |
| --- | --- | --- |
| 五路资源 | 各自领域 Query | 协调读取强制最新；默认策略见[前端数据层](../../architecture/data.md) |
| 协调快照 | `dashboard/snapshot` | 只用于当前读取，不长期保留 |
| 展示快照 | `dashboardStore` | 进程内；完整快照才更新 `lastUpdate` |
| 持久化快照 | `la-pluma-dashboard-cache` v1 | 仅完整提交写入；恢复校验版本/形状/语义边界/未来时钟偏差；旧 v1 活动摘要缺 `status` 仍可恢复 |
| 刷新错误 | `dashboardStore.lastRefreshError` | 仅运行期；成功提交或 `reset()` 清空 |
| 设备样本 | `device-mirror/device-stats` + `dashboardStore` | 内存；不单独持久化，随完整快照夹带 |

## 回归与关联

改动时在浏览器与真实链路核对：

- 完整快照原子提交：单路失败、坏载荷或 completion 越界整体失败并保留旧快照；协调器单飞、`force` 补一次、探针不否决、预期失败静默。
- 活动卡 phase 矩阵；缓存 v1 的版本/形状/时钟偏差校验，失败刷新不覆盖成功缓存。
- 设备采样：同一 `dataUpdatedAt` 的缓存回放不重复追加，新时间戳逐次追加（最多 36 个），`null` 与非法字段保旧。
- 订阅隔离：采样投影返回 `null` 不推动兄弟区域；流程卡独占执行订阅与终态提示；预览入口不条件卸载、预览画面不导航。
- 连接通知：只有 `offline`/`unavailable` 发送固定 id 的常驻 toast，`checking` 保持当前通知，恢复自动 dismiss。
- 掉落摘要：同关卡累加、跨关卡合并为 `items`、同物品按 `itemId` 合并；卡片不显示关卡代号，`recent` 保留用于缓存兼容。

剩余边界：温度去重依赖 `dataUpdatedAt` 与缓存对象身份，同一毫秒内两份完全相同的采样可能被视为重复（5s 轮询下属理论边界，未引入序列号）；首屏骨架保留自己的网格测量与 DOM；总览没有展开/折叠状态；真实执行、停止与占用路径由执行契约保证。
