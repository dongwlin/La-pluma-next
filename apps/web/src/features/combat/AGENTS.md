# 作业页开发指南

本指南拥有 `apps/web/src/features/combat/` 的页面布局、面板/弹层组合、局部状态与本地兼容键落地约束，以及已收敛的 UI 禁止项；不拥有搜索、预览、队列/作业集、执行与进度契约。下文未特别说明的领域组件名指本目录 `components/`，shared 组件沿用 `@/shared/*` 名称；`model/`、`hooks/`、`api/`、`styles/` 相对本目录，其余 `src/` 路径相对 `apps/web/`。

## 页面与组件布局

- `src/pages/combat/CombatTasks.tsx` 只挂 `PageShell`（`pageKind="combat"`、`layout="workspace"`、`surface="borderless"`）与 `CombatWorkspace`；`CombatWorkspace` 是唯一状态协调者，子组件只消费 `combatPanelTypes.ts` 的投影与回调，不直接发业务请求、读写浏览器存储或自建状态所有者。设备布局只经 `DeviceMonitorLayout variant="standard"`（配置加载失败也用它承载 `ConfigLoadCard`），主区放模式 tab、执行进度、执行状态与当前任务面板，不新建页面级设备网格或直接挂 `DeviceMonitorPanel`。
- 普通作业任务卡 `CombatCopilotTaskPanel` 保持来源输入区加队列列/参数列双列结构；执行、终止与等待态“开始下一关”只在标题操作区出现，队列行只保留勾选、移动、删除与打开详情，等待态的继续/跳过/重试只在队列或状态面板对应位置出现，作业集摘要只保留重置进度。清空队列与重置进度确认走 `ConfirmAlertDialog`，删除/清空不使用 `window.confirm`。
- 预览、作业集摘要与队列行详情统一走 `CombatCopilotDetailLayer`（桌面非模态右侧 Sheet、移动底部 Sheet、发现弹窗打开时 `stacked` 模态叠加），详情字段优先扩展 `DetailBody`，不在任务区再建独立预览卡、队列详情弹窗或第二套抽屉逻辑。发现/匹配/干员筛选弹窗复用 `DialogFrame` 系组件，结果分页与关键词只留弹窗局部状态；关卡选择与说明复用非模态 `Popover`，不复制标题栏、关闭按钮或滚动壳层。

## 数据与状态边界

- 只读搜索/发现/列表资源归 `model/queries.ts` 与 `combatKeys`；搜索请求身份与取消代次沿用 `useCopilotSearch`，旧响应静默、`AbortError` 不算失败。预览不是普通 Query 资源，归 `useCopilotPreview`/`CopilotPreviewSession` 并复用其取消与清理；切换当前执行配置时清空预览并移除 `copilot-set-plan` 计划缓存。
- 面板局部输入（关键词、识别方式、发现筛选/视图、悖论搜索词等）放 `CombatWorkspace` 创建的 `PanelStateStore`，面板用 `usePanelState` 订阅自己的字段，工作区本身不订阅；仅跨刷新保留的发现偏好写入既有 `copilotDiscoveryPreferences` 键。队列归 `useCopilotQueue`，本地键 `la-pluma-copilot-queue-v1` 保留版本信封与坏数据保护，勾选只是会话状态；配置草稿与选择结果走 `combatConfigAdapter` + `useUserConfig`（`combat-tasks` / `combatConfigSyncPending`），保留既有本地键和旧值迁移。
- `la-pluma-combat-run-meta-v1` 只按 `runId` 记录条目到 step 的映射供展示重建，不是完成事实；完成、失败、终止与进度只读服务端 Run 快照与既有投影。执行只经 `useCombatExecution` → `task-execution` 的 controller，并按当前 `profileId` 归属；页面不新建第二份运行身份、轮询或 Query 缓存，不用常驻进度 toast。重置作业集进度成功时，须同时清本地完成展示、同步队列选择、失效作业集计划 Query 并作废旧 Run 展示。

## 禁止项

- 禁止恢复已移除的界面模式：独立预览卡片、独立队列详情弹窗、作业集勾选列表、清除预览/独立导入按钮、关卡或路径提示、队列行理智徽标、发现卡片选中态，以及把搜索卡片 URI 回写主输入框；JSON 导入与识别方式保持在输入区的复合控件内，不拆成独立一行。
- 禁止在队列行、作业集摘要、进度/状态面板重复放置执行、终止或删除入口；禁止把等待态继续/跳过/重试放错面板，或为详情另写抽屉/Sheet、portal 与 outside-press 逻辑。
- 禁止在模块说明中复述可由控件或状态直接读出的标签、状态或操作结果，也不展示没有可靠来源的读数；可保留解释操作前提或无法从控件与布局推断的限制的短提示。
- 禁止把搜索/预览/队列/面板状态/执行进度另建为第二份可写真相；只读资源使用既有 Query 缓存，队列只走既有版本化本地键，面板状态留在 `PanelStateStore`，完成事实只读 Run 快照。禁止绕过 `combatConfigAdapter`/`useUserConfig` 保存配置，禁止破坏本地兼容键与旧值迁移，禁止把 Run 元数据或队列勾选当完成依据；禁止恢复 `maa://`、旧 `/agent/*` 或 CLI 字符串执行兼容面。

## 验证

布局、弹层或样式改动后运行 `pnpm --filter la-pluma-next-client stylelint`，并在浏览器核对桌面/移动布局、深浅主题与弹层层级；搜索取消、预览竞态、队列/作业集提交、手动继续/跳过、重置进度、配置同步与切换配置需在真实服务与设备链路核对，静态检查不能证明运行时所有权。

## 延伸阅读

| 入口 | 用途与阅读时机 |
| --- | --- |
| [作业域契约](../../../../../docs/specs/domain/combat.md) | 修改搜索、预览、队列/作业集、执行与进度投影或重置进度前 |
| [前端数据层](../../../../../docs/architecture/data.md) | 调整 Query key、配置适配器、本地队列/元数据兼容或写后失效前 |
| [执行身份与生命周期](../../../../../docs/architecture/execution.md) | 修改执行提交、观察、停止、身份恢复或全局 Run 展示前 |
| [设计规范](../../../../../DESIGN.md) | 修改视觉、控件、弹层、布局、间距或主题前；设计规则的单一来源 |
