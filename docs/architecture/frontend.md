# 前端架构与所有权

本文件维护前端依赖方向、状态所有者、URL/Activity 生命周期、兼容入口与主题契约。

## 分层与公开面

生产源码按 `app → pages → features → shared` 分层；跨功能域依赖必须经过该域根入口并保持无环。

| 层 | 职责 | 约束 |
| --- | --- | --- |
| `app/` | 组装 Router、Provider、全局观察、布局与页面出口 | 不承载领域配置或执行状态机 |
| `pages/<domain>/` | 组合 `PageShell`、领域工作区与布局；标题由顶栏提供 | 只经 `@/features/<domain>` 根入口消费领域能力 |
| `features/<domain>/` | 自持领域组件、hooks、纯模型、API、类型、样式与状态所有者 | 以 `index.ts` 为唯一对外入口；域内相对 import；不依赖 `pages` 或 `app` |
| `shared/` | 通用 UI、协议传输、Query 基础设施、路由词汇、通用 hooks 与纯函数 | 不感知业务域；`shared/api` 不新增业务端点，`shared/query` 不持有领域资源 |

页面域为 [总览](../specs/domain/dashboard.md)、[自动化](../specs/domain/automation.md)、[作业](../specs/domain/combat.md)、[肉鸽](../specs/domain/roguelike.md)、[养成](../specs/domain/training.md)、[统计与识别](../specs/domain/statistics.md)、[日志](../specs/domain/logs.md)、[设置](../specs/domain/settings.md)，各域的面板、模型、命令与回归入口集中在对应文档。跨页能力是非页面微域：`execution-profiles`、`task-execution`、`user-config`、`game-data`、`resource-invalidation`、`runtime-status`、[device-mirror](../specs/domain/device-preview.md)、`operator-quotes`；非页面域仍有明确业务边界，不能成为任意端点的集合。

允许领域之间按公开面单向协作，例如 `statistics → training` 使用队列与材料命令、`runtime-status → task-execution` 消费运行投影；不要求领域之间零 import。`task-execution` 是特殊下层，只能依赖自身与 `shared`。分层与页面职责约束以实现 `apps/web/scripts/guardrails.ts` 为准。

## 状态的唯一所有者

| 状态或资源 | 所有者 | 消费方边界 |
| --- | --- | --- |
| Run 身份、生命周期和终态 | 服务端 Run；前端 `ExecutionController` 持有提交意图、持久化身份、观察与按身份停止 | 页面订阅控制器；不从请求结束、断网、页面隐藏或旧进程字段推断完成 |
| 后端健康与全局运行展示 | `runtime-status` 的健康探针写连接健康；`useRunStatusProjection` 从控制器写 `statusStore.runStatus` | 健康与运行分开；`GET /api/version` 探针不写运行字段 |
| 运行环境诊断 | `runtime-status` 的诊断会话与面板 | 保留能力，当前无页面挂载；重新接入时沿用懒加载、单在途、可取消，且不进入 Query、`statusStore` 或持久化 |
| 自动化、作业、肉鸽与通知配置草稿与提交 | `user-config` 协调器按 key 管理通道，域适配器负责 wire 编解码与完整提交（通知模型与适配器归 settings 域） | 页面不建第二份串行队列；自动化按当前执行配置 UUID 建通道，提交只写该配置的 taskFlow |
| 执行配置文档与当前配置 | `execution-profiles` 的文档 Query、命令与顶栏切换器 | 页面、Zustand 与设置面板不复制当前配置或 profile 列表；切换写服务端 `activeProfileId` 并发布 `profile` 作用域 |
| 设置与养成配置、命令 | settings 的 `connectionConfig`、`autoUpdateConfig`、`deviceConnection`、`notificationConfig`、`updateCommands`；training 的 `queueCommands`、`settingsCommands`、`planCommands`、`planValidity` | 模块级所有者裁决迟到结果、pending 与计划前提；表单只编辑、订阅、发送意图；设置草稿按 profile UUID 分所有者 |
| 服务端只读资源 | 所属领域的 Query 定义与 key | 不在页面或 Zustand 再存一份可写资源；配置草稿、Run、日志与 WebRTC 会话不放进 Query |
| Dashboard 完整展示快照 | `snapshotRefresher`、`snapshot` 与 `dashboardStore` 投影 | 五路业务读取全部成功且载荷有效才原子提交；单路失败保留上一份完整快照 |
| 实时与历史日志 | `realtimeLogStream`、`historyLogSession` 与日志命令 | 页面不另建轮询或缓冲；过滤、折叠与导出是独立纯模型 |
| 设备预览 | `device-mirror` 的预览会话、transport、截图快照与基础设施操作 | 预览暂停或断连不等于停止任务；Dashboard 仅消费共享预览会话与快照 |
| 跨域写后刷新 | `resource-invalidation` 端口 | 写成功后发布精确作用域；端口不传数据、不持有缓存，消费域决定刷新方式 |
| 面板局部状态 | 最近的面板或工作区 | 搜索词、选中项、展开状态按实际共享范围上移，不提升为第二份业务真相 |

## 读取、缓存与写后刷新

`QueryProvider` 注入应用级唯一 QueryClient，页面重挂载不重建缓存。默认值、重试分类、各资源 key 与覆盖策略见[前端数据层](data.md)。

- `execution-profiles` 唯一持有服务端执行配置文档、profile 列表与当前 `activeProfileId`，并负责创建/切换与当前配置 taskFlow 落盘；其他域只读取当前 UUID 或经其公开命令修改。
- `game-data` 唯一持有仓库、持有干员、干员目录与图标版本；training 与 statistics 共用其公开面。
- `training` 持有队列、候选、状态计数、设置、计划与材料命令；`statistics` 持有掉落、开放关卡与识别命令编排。
- 账户级 Query（仓库、持有干员、目录、掉落、队列、候选/计数、活动与总览快照）的 key 带当前 `profileId`；请求同时把该 `profileId` 传给服务端，切换配置后以新 key 读取，不展示上一配置的缓存。`placeholderData` 只复用同一 profile 的旧值。`schedule-execution` 执行投影是进程级全局键，不带 `profileId`，需要区分配置的字段由消费方按自身 `profileId` 过滤。
- 账户级命令（识别解析、队列增删排序与设置、计划生成/应用/同步、训练候选读取）同样绑定当前 `profileId`；没有当前配置时不提交写入。掉落、材料与干员报价等游戏级读取保持全局。
- 执行提交同时把当前 `profileId` 写入请求体与执行身份；作业集、作业队列、通用任务与肉鸽按该配置解析连接与账户进度。执行身份记录的 `profileId` 参与页面归属判断：战斗、肉鸽与 Dashboard 只观察、继续和停止当前配置发起的 run，切换配置后上一配置的 run 不再出现在本页执行投影中；链式 Run（`run_daily_chain`）按计划而非当前配置归属，自动化和 Dashboard 按 scope 与 operationId 认领，切换配置后仍继续观察和停止该链，其它配置的普通 Run 仍在服务端继续。`schedule-execution` 这类全局投影由消费方按自身配置过滤。
- Dashboard 从 Run 快照的 `activeRuns` 读取全部活动 run，并按 Run 的 `profileId`（链式执行回退到 `progress.profiles[].profileName`）展示各配置的并发状态与进度；当前配置的 run 单独标记，其它配置的 run 不阻止当前配置启动，设备冲突由服务端按 `deviceKey` 占用检查返回 `execution.busy` 拒绝。
- `automation` 持有活动与 schedule 执行投影；Dashboard 经领域 Query 并发读取活动、schedule 执行、队列、今日掉落、今日开放关卡，协调读取强制新鲜且不叠加重试。
- `settings` 持有连接、实例选项、资源源、通知配置模型与适配器、版本与诊断状态；连接/实例选项按当前 profile UUID 分所有者并写服务端 profile，资源源/渠道/自动更新与通知配置写维护/设置文档；`device-mirror` 持有预览会话、快照与基础设施状态。

配置与命令写入不经过只读 Query 生命周期。写成功后领域命令刷新自己的缓存并经失效端口通知受影响资源，失败不发布虚假成功。失效 hook 在 Activity 隐藏时注销，恢复后按 revision 补发隐藏期间错过的失效；完整作用域映射见[前端数据层](data.md#4-共享资源归属与失效端口)。

## URL、保活与副作用生命周期

React Router 7 的 `BrowserRouter` 是 tab 与 URL 的唯一事实来源。`AppRoutes` 把 `/`、`/app`、`/app/` 与未知 tab 归一到默认页；`Layout` 负责导航外观与按 tab 的滚动恢复。`VisitedWorkspaces` 只创建访问过的页面，通过 React `Activity` 切换可见性，因此不使用会随导航卸载上一页的 `<Routes>`/`useRoutes`。安装后的 PWA 也使用 URL 历史导航，刷新与深链保留当前页；升级前 `history.state` 中的旧 tab 记录不再读取。

Activity 隐藏保留页面 React 状态并清理 Effects；它与真正卸载、浏览器刷新、`document.hidden` 是不同事件，不能用同一个 cleanup 推断业务结束。

| 所有者 | Activity 隐藏时 | 恢复或刷新时 |
| --- | --- | --- |
| 应用执行观察、运行投影、健康探针 | 位于 AppShell，页面切换不解除 | 以已保存身份与服务端快照恢复观察，不重放命令 |
| 模块级配置和命令所有者 | 草稿、串行提交、更新与计划命令继续由原所有者持有 | 订阅恢复；迟到响应仍须通过 revision 或版本裁决 |
| Query 观察者 | 随 Effect 注销；取消行为由具体 Query 与 signal 决定 | 按缓存新鲜度重取，不另建请求 |
| 日志会话 | 实时流取消在途读取、停止计时并保留缓冲；历史会话取消读取并保留选择 | 立即重读实时；历史重读列表并重试被取消的读取；手动暂停不被恢复事件清除 |
| 设备预览 | 应用级 `PreviewSessionProvider` 保持连接、采样与基础设施操作；页面只解除视频绑定并截留最后一帧 | 复用同一视频流并先以截留帧占位，直到新视频元素渲染首帧；文档隐藏时已建立的 live 连接保留 3 分钟缓冲，超时释放并在可见时重连；等待启动接口返回期间隐藏立即中止，snapshot 立即暂停并在可见时重拍 |
| 排序与模态交互 | 清理 document 事件、pointer/rAF、焦点与滚动副作用 | 保留的 UI 状态由所属面板恢复，不能留下后台监听 |

默认 Query 策略不意味着所有会话都随 `document.hidden` 停止；日志、预览与业务刷新各有契约。

## 兼容入口与移除规则

旧 `/api/agent/*` 端点已由 Go API 取代；前端保留的是界面模型与本地状态兼容，不是旧 HTTP 路由的兼容层。

| 兼容项 | 现状与处理 |
| --- | --- |
| Run 旧模型字段（`AgentRun`、`RunSnapshot`、`RunProgress`、`StopMode`/`RunStopIntent`） | `task-execution/api` 将服务端裸 Run 投影为旧组件模型（`queued→accepted`、`paused→waiting` 等），组件契约不改；新调用必须使用服务端 `runId` 与 `run.not_found`/`run.state_conflict` 语义 |
| `stopTask()` 与旧停止导出 | 公开导出保留作兼容层：列出活动 Run 后逐个立即停止；新代码一律 `stopRun(runId)`，页面按当前 profile 的 tracked Run 停止 |
| 旧任务/配置适配 | `execution-profiles`、`automation`、`combat`、`roguelike`、training 等把 Go wire 数据适配为旧 UI 模型；Fight `params.stages` 与其 `smart`/`pinned`/`trainingOperators` 标记在读取/保存间保留（旧 `baseID#N` 拆分读时折叠），`commandId`/camelCase 参数与 Roguelike CLI 形状在保存/提交时归一为 Go TaskFlow/Step，不恢复 CLI 字符串执行 |
| 作业集 `app`/`cli` 模式别名 | 前端映射为 `continuous`，`manual` 保留逐项 `paused` + `continue`/`skip`；本地元数据 key `la-pluma-combat-run-meta-v1` 仅作展示映射，服务端 Run 是终态唯一来源 |
| `la-pluma-copilot-queue-v1` 本地作业队列 | 保留 `{version:1,entries:[...]}` 信封、版本校验与 50 项上限，不清空损坏/未知版本旧数据；升级须新增版本或迁移 |
| `maa-task-flow-execution` 旧断点 | 仅由 `useAutomationExecution` 首份快照后只读迁移一次，接受 24 小时内既有 Run 关联，不触发启动或重试 |
| `maa-task-flow`、`maa-schedule` 旧草稿 | `maa-task-flow` 仅在旧 `maa-execution-profiles-v2` 不存在时读取并迁入当前配置，随后从本地移除；`maa-schedule` 保留原键（承载本机暂停时间点），不随任务流迁移或删除 |
| 旧 `automation-tasks` 配置 | 仅服务端迁移输入；新写入走 profile taskFlow，不再调用旧 `/config/automation` 保存任务流 |
| 旧 SQLite/JSON 数据 | 旧 JSON 只读迁移（见[迁移手册](../guides/migration.md)）；历史 Run 的旧 operation/错误码字段缺失按展示缺省处理，不推断成功 |
| 旧 `/api/agent` 调用方 | 不保留兼容路由；按 [HTTP API](../api/http.md) 迁移到 `/api/*`，未定义路由返回 `request.not_found` |

兼容项只有在生产源码、公开导出与支持窗口均确认无消费者后才能移除；本地持久化升级需覆盖升级后首次访问与长期未打开页面，清空存储、重放启动或删除服务端 Run 记录不被接受。回滚前端时保留服务端 Run、配置与 pending 标记，先观察当前执行；不把旧 UI 缺失字段当作重提理由。

## 主题

主题系统把「明暗模式」与「界面主题」分开：模式决定 `light`/`dark`/`system`，主题决定是否在 shadcn 语义变量之上叠加视觉包。当前只注册 `default`；默认主题不写 `data-theme`，完全保持 shadcn 基线。额外主题只能作为可整体卸载的独立主题包接入。

- **模式**：由 `ThemeProvider`/`useTheme` 管理，同时给 `html` 与 `#app-root` 加 `.dark`；组件与页面不得自行操作 `.dark` 或创建局部主题开关。
- **存储**：模式与 `themeId` 一起持久化在 `lpn-ui`；旧 zustand persist 键 `ui-storage` 只在升级迁移时读取，任何路径不得再写入。
- **注册表**：`apps/web/src/shared/theme/registry.ts` 的 `THEMES` 是唯一注册点，`ThemeDefinition` 含 `id`、`name`、`description`、`boot.light`/`boot.dark` 与 `swatches`。`DEFAULT_THEME_ID='default'` 是特殊 id，选择它时移除 `html[data-theme]`，其他主题写入 `data-theme="<id>"`。
- **首帧**：`createBootScript()` 在构建期序列化 `ThemeDefinition.boot` 并注入 `index.html`，首帧应用目标背景、`theme-color` 与状态栏样式；PWA manifest 的 `theme_color` 是静态默认值，运行时由启动脚本改写 meta。
- 设置页「外观」直接读取 `THEMES`，新增注册项后无需改页面。

三层模型：

| 层 | 内容 | 归属 |
| --- | --- | --- |
| Tier 1 | shadcn 语义 CSS 变量（`--background`、`--card`、`--primary` 等） | `src/styles/index.css` 的 `:root`、`html.dark, #app-root.dark` 与媒体查询 |
| Tier 2 | 主题私有材质变量，使用主题自有前缀（液态玻璃为 `--glass-*`） | 主题包的 `tokens.css` |
| Tier 3 | 皮肤层 CSS，锚点仅限 shadcn 的 `data-slot` 与应用语义区域的 `data-region` | 主题包的 `skin.css` |

Tier 3 红线：不改 DOM、不动交互度量，只动视觉材质（背景、边框、阴影、`backdrop-filter`、圆角、字重、图标线宽）；不得新增页面级类名，也不得要求页面增加包装元素。

主题包形态与卸载契约（新增主题时约定，当前只注册 `default`）：

1. 目录 `apps/web/src/themes/<id>/tokens.css` 与 `skin.css`；
2. `registry.ts` 中恰好一条 `ThemeDefinition`；
3. `index.css` 末尾两条 `@import`（或等价单一入口）。

删除目录、注册项与导入后，应用必须在 shadcn 基线上完整可用。默认基线不得引用任何主题私有变量、类名或锚点；主题不能成为页面结构、交互或数据的前置条件。默认基线保持实色，不使用 `backdrop-filter` 作为表面材质（shadcn 生成弹层的 scrim 除外）。

新增主题 checklist：

1. 按 Tier 1/2/3 拆分 `tokens.css` 与 `skin.css`；变量加主题前缀，锚点只用 `data-slot`/`data-region`。
2. 注册 `ThemeDefinition`，补齐名称、描述、首帧色卡与色卡项；`default` 保持零覆盖。
3. 接入导入，确认移除主题包后基线仍完整可用。
4. 验证设置页出现新主题、`data-theme` 写入/移除与 `lpn-ui` 恢复正确。
5. 在主题画廊核对「主题 × 模式」矩阵与启动首帧。
6. 补齐 reduced-motion / reduced-transparency / contrast 降级；主题必须同时提供浅色与深色取值，并在自己的皮肤层处理降级。
7. 视觉验收记录结构依据并人工核对深浅模式；视觉规则留在 [DESIGN.md](../../DESIGN.md)，不复制 token 表。

## 组件与样式

`main.tsx` 只引入启动族 `styles` 并挂载 App。全局层序、语义 token 与 chrome 视觉归 `apps/web/src/styles/`；领域页面 CSS 放在 `features/<domain>/styles/`，由领域根入口引入并归入 `@layer page`。通用组件复用 `apps/web/src/shared/components/`（统一从 `@/shared/components` 引入），新增页面不重复实现导航、安全区或主题；组件 API 直接读源码与类型，视觉规则读 [DESIGN.md](../../DESIGN.md)，本仓库不再维护逐组件清单。

客户端 `verify` 执行依赖与页面职责护栏、lint、stylelint、类型检查与构建；布局、交互和生命周期需要在浏览器中人工核对，静态护栏不证明运行时所有权。性能采样的场景、方法与限制见 [apps/web/scripts/browser/performance/README.md](../../apps/web/scripts/browser/performance/README.md)；比较必须保持构建、数据、设备、浏览器与操作语义一致，不能根据结构缩减推断性能提升。
