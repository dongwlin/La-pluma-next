# 设置页开发指南

本指南拥有 `apps/web/src/features/settings/` 的配置页组件与表单实现规则、新增卡片约束、目录级 UI 禁止项及验证要求；不拥有页面布局尺寸（见设计规范）、设置数据、保存、设备命令、预览与维护更新契约。下文未特别说明的领域组件名指本目录 `components/`，shared 组件沿用 `@/shared/*` 名称；`model/` 与 `hooks/` 相对本目录，其余 `src/` 路径相对 `apps/web/`。

## 页面布局

- 路由页只组合 `PageShell` 与 `SettingsWorkspace`；`SettingsWorkspace` 编排区块与页内目录，并负责设置域导航、设备活动与按 profile 缓存的 owner 清理。区块统一经 `SettingsSection` 输出，区块标题在卡片外，目录只经 `SettingsSectionNav`；网格宽度、目录尺寸与样式契约以 [DESIGN.md](../../../../../DESIGN.md) 的页内目录与布局规则为唯一来源，不在页面组件内另建标题清单或导航。
- 区块 ID、标题与目录顺序由 `model/settingsSections.ts` 的 `SETTINGS_SECTION_IDS`/`SETTINGS_SECTION_LABELS` 维护（基础 ID 来自 `configSection.ts` 的 `CONFIG_SECTION_IDS`）；页面实际渲染顺序由 `SettingsWorkspace` 中 `SettingsSection` 的排列决定。新增 section 时同步两处，目录项与锚点自动派生。
- 区块滚动与目录跳转只改变滚动位置与高亮，不重挂载面板、不清草稿、不取消设备命令；不要用顶部 tab、折叠面板、独立页面或第二个滚动宿主替代现有目录。

## 卡片与表单行

- 每个区块最多一张卡片。新增设置项优先放进对应现有区块的卡片；只有确实属于新领域时才新增 section，并同步 `SETTINGS_SECTION_IDS`、`SETTINGS_SECTION_LABELS`、`SettingsWorkspace` 中的 `SettingsSection` 与页内目录，不在旧区块旁并列新入口。
- 自动保存表单使用 `ConfigEditorCard`（`Card` + `CardContent.app-stack-card`）：传入 `feedback`、`onRetryLoad`/`onRetrySave`、`onFieldBlur`；加载中显示 `Loading`，读取或保存失败由 `useConfigDraftPanel` 的反馈呈现，不在内容区另画一套错误壳层。
- 不保存的展示/选择卡片（如 `AppearanceCard`）可直接使用 `Card` + `CardContent`；需要多行堆叠的组合卡片使用 `Card` + `CardContent.app-stack-card`，其子面板（如 `SettingsUpdatesPanel` 中的 `AutoUpdateConfigPanel`、`ComponentUpdatePanel`）使用普通 `section` 或 fragment，不各自再包 `Card`，卡片内不再嵌套卡片。
- 表单行优先复用 `ConfigFieldInput`、`ConfigFieldSelect`、`ConfigFieldCheckbox`、`SwitchSettingRow`：统一左标签右控件的 `min-h-11` 横向结构，不重新手写 `Field`/`Input`/`Select` 组合。需要说明时只在 `hint` 写无法从标签或布局推断的限制（范围、留空/0 的含义等）。
- 卡片内部行间距由 `app-stack-card` 提供，区块间距与标题位置由 `SettingsWorkspace`/`SettingsSection` 提供；不另加卡片级 margin、gap 或宽度覆盖。新增或调整卡片时保持深浅主题、移动端单列与 `xl` 双列行为一致。
- 卡片不使用 `CardHeader`、`CardTitle`、`CardDescription` 或 `CardAction`，不在卡片内重复区块标题、副标题或介绍段落；卡片内部确有子组时用行标签或必要的行内小标题，不用卡片头壳层。区块标题在卡片外，卡片只承载内容。
- 不写复述控件用途或操作结果说明，也不把已被行标签、状态行或 toast 表达的信息再写成常驻段落；只有无法从界面推断且未在别处展示的行为限制（如自动更新的服务端触发条件）才保留短提示。

## 禁止项

- 禁止为配置卡片添加手动保存按钮、底部保存条或独立的 Save/Cancel 操作区；保存走既有自动保存链路。
- 禁止在卡片内新建配置草稿、保存队列、普通只读 Query 或浏览器存储。新增配置编辑通过 settings 域的模块级 owner hook 与 `ConfigDraftOwner` + `useAutoSave` 完成；通知配置沿用 `user-config` 协调器的 `notifications` 通道（模型、适配器与 API 归 settings 域），不另建草稿或保存队列；显式设备/维护命令沿既有 owner/hook 与领域 API 边界处理，不新增第二份轮询、重试或取消状态机，命令结果不放进 Query 缓存，展示组件不复制 draft/revision/pending 或跨面板共享可变状态。
- 禁止绕开既有反馈：自动保存反馈使用 `useConfigDraftPanel` + `ConfigEditorCard`，设备命令与更新使用既有固定通知 id；保存成功保持静默，失败沿用页内错误/重试或 toast action，不新增常驻状态行、成功提示或警告徽标。
- 禁止恢复已移除的入口与部署细节（CLI 更新、配置目录、资源卡片自动更新/告警、外部预览服务控制、最近任务行、资源就绪徽标、底部更新按钮等）。

## 验证

卡片或布局改动后运行 `pnpm --filter la-pluma-next-client stylelint`，并在浏览器核对 `xl` 上下布局、目录滚动高亮、深浅主题与弹层；静态检查不证明布局和交互。

## 延伸阅读

| 入口 | 用途与阅读时机 |
| --- | --- |
| [设置域契约](../../../../../docs/specs/domain/settings.md) | 修改设置数据、保存反馈、设备命令、预览/身份或组件更新交互前 |
| [设计规范](../../../../../DESIGN.md) | 修改视觉、控件、弹窗、间距、页内目录或主题前；设计规则的单一来源 |
