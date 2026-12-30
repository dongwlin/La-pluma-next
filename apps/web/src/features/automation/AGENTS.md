# 自动化页开发指南

本指南拥有 `apps/web/src/features/automation/` 的页面布局、任务流/编辑/计划/通知卡片的组件与行结构、局部状态落点和已收敛的 UI 禁止项；不拥有任务流行为、配置/执行/调度与通知契约。下文未特别说明的领域组件名指本目录 `components/`，shared 组件沿用 `@/shared/*` 名称；`model/`、`hooks/`、`api/` 相对本目录，其余 `src/` 路径相对 `apps/web/`。

## 页面与组件布局

- `src/pages/automation/AutomationTasks.tsx` 只挂 `PageShell`（`pageKind="automation"`、`layout="workspace"`、`surface="borderless"`）与 `AutomationWorkspace`；工作台通过 `DeviceMonitorLayout variant="workbench"` 的 `sequence`/`editor`/`support` 组合：流程列放任务流与结果卡，编辑列放任务配置，支持列先设备画面再计划卡与通知卡。无当前执行配置或配置未就绪时，用 `DeviceMonitorLayout variant="standard"` + `ConfigLoadCard` 提前返回，不渲染半成品三栏。
- 任务流与任务配置是两张独立卡片：任务流卡保持队列式扁平行（拖拽手柄/执行状态图标、名称按钮、启用开关，多选时换复选框），删除只走桌面右键菜单或触屏长按多选/底栏批量操作，不恢复行内常驻删除按钮；任务配置标题固定“任务配置”，名称/重复设置/失败策略收在标题栏溢出菜单的 `DialogFrame` 表单，编辑正文不再内联这些元数据控件。阶段编辑器是字段的局部编辑器，不另包卡片。
- 字段说明位置由字段模型决定：气泡提示用 `FieldHint` 且触发点贴近标签或阶段块标题，复选框也不放到行尾；只有非气泡说明才在控件下方显示常驻文案，不重复同一文案。计划卡使用单卡片结构（头部计划选择与溢出菜单、配置队列、失败策略、定时 chips、底部单一执行动作），通知卡使用渠道区块加总开关；卡片不叠重复标题、计数徽标或说明段落。
- 排班编辑器是独立 `DialogFrame size="4xl"` 资源入口，内部维护单文件草稿并显式加载/新建/保存；弹窗统一组合 `DialogFrame`/`DialogBody`/`DialogFrameFooter`，删除计划走 `ConfirmAlertDialog`，菜单与选择字段沿用 shared `DropdownMenu`/`Select`，不复制标题栏、关闭按钮或滚动壳层，也不传标题下说明。

## 数据与状态边界

- 任务流草稿只在 `AutomationWorkspace` 经 `createAutomationConfigAdapter(activeProfileId)` + `useUserConfig` 持有；修改先由 `model/*` 纯模型或 Workspace 纯函数生成新数组，再经同一通道保存。子组件只接收回调和状态，不新建草稿、保存队列或直接写 `execution-profiles`/`localStorage`。通知配置由 `NotificationSettings` 独占自己的 `notificationConfigAdapter` + `useUserConfig` 通道，与任务流隔离。
- 执行只经 `useAutomationExecution`（Workspace 调用一次，向流程/结果/计划卡分发只读投影与提交、停止意图）；计划与配置数据归 `execution-profiles`，只读资源归 `model/queries.ts` 的既有 options/key；跨域能力通过 `training`/`game-data`/`settings` 公开面使用。组件不新建执行 hook、Run 身份、Query key 或第二份通知通道；`isFlowEditingLocked` 只锁编辑控件、排序与删除等操作，不阻止查看任务配置。
- 局部 UI 状态放在最近所有者，跨行或跨列共享才上移到 Workspace；列表拖拽、键盘排序与取消恢复复用 `useListSorting`，长按复用 `useTaskRowLongPress`。不因新增按钮或提示而新增持久化或全局 store。

## 禁止项

- 禁止恢复重复信息与旧装饰：任务配置标题里的任务名/序号/上游 task key，流程行的序号节点/连接线/副标题/行高亮，重复的标题/计数/状态徽标，以及 `DialogFrame` 标题下说明。
- 禁止把任务名称、每周/每日执行设置或失败策略放回编辑正文，或恢复手动保存按钮、保存状态/脏标记、删除撤销恢复；任务选择器不恢复任务图标、尾部加号或图标 plumbing。
- 禁止恢复已移除的旧布局与入口：计划的时间行/时区说明/整行新增按钮、配置勾选列表或上下移按钮、菜单图标/徽标；通知卡的保存按钮、渠道说明或“未启用任何渠道”提示；关闭前识别选项等已移除的字段与提示。删除/清空确认不得使用 `window.confirm` 或私有模态壳层。
- 禁止绕开所有者：不得直接写配置、`localStorage`、新建 Query/query key、plan/profile 副本、第二个 `useAutomationExecution` 或通知通道；既有只读 queryOptions 与连接测试、通知测试等显式命令 API 调用按现有组件边界使用。不得重新锁住执行期间的任务查看；字段与配置修改只经既有 model helper、owner hook 与回调。

## 验证

布局、卡片或样式改动后运行 `pnpm --filter la-pluma-next-client stylelint`，并在浏览器核对三列/双列/单列布局、粘性列、深浅主题、右键与长按多选、弹窗及字段提示位置；涉及保存或执行接线时复核自动保存重试、失败保留草稿与运行中查看任务配置。静态检查不证明布局和交互。

## 延伸阅读

| 入口 | 用途与阅读时机 |
| --- | --- |
| [自动化域契约](../../../../../docs/specs/domain/automation.md) | 修改任务流、任务编辑、计划展示、通知配置或自动化页面行为前 |
| [日常流程与定时触发](../../../../../docs/specs/domain/scheduling.md) | 修改任务流保存与执行、计划编译/执行、cron 或周计划/每日一次语义前 |
| [前端数据层](../../../../../docs/architecture/data.md) | 调整配置适配器、协调器通道、Query key、通知保存或跨页失效接线前 |
| [执行身份与生命周期](../../../../../docs/architecture/execution.md) | 修改执行提交、观察、停止、身份恢复或链进度前 |
| [设计规范](../../../../../DESIGN.md) | 修改视觉、控件、弹窗、断点、层序或主题前；设计规则的单一来源 |
