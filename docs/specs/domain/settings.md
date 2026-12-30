# 设置

本域拥有设置页页面布局、区块组合、配置草稿与保存、通知渠道配置、设备命令、预览/身份配置、组件更新与自动更新；服务端字段见 [配置与跨平台支持](../../guides/configuration.md)。

## 页面布局

- 路由页 `ConfigManager` 使用 `PageShell`（`pageKind="config"`、`layout="workspace"`、`surface="borderless"`）挂载 `SettingsWorkspace`；工作区编排设置区块与页内目录，并负责设置域导航、设备活动清理与按 profile 缓存的 owner 清理。
- 工作区根节点居中并限制局部宽度：`max-w-6xl`（72rem）、`gap-6`（1.5rem）；`xl` 及以上为内容列 `minmax(0,1fr)` 加 `13rem` 目录列，采用 `items-start` 与 `gap-10`（2.5rem），小于 `xl` 保持单列并隐藏目录。内容列自身纵向区块间距为 `gap-10`。
- 每个区块由 `SettingsSection` 输出 `settings-section-<id>` 锚点、`scroll-mt-(--layout-content-sticky-top)` 与卡片外的 `h2.app-section-title`，内容容器在其下 `mt-3`（0.75rem）。区块 ID、标题与目录顺序由 `SETTINGS_SECTION_IDS`/`SETTINGS_SECTION_LABELS` 维护（基础项来自 `CONFIG_SECTION_IDS`）；页面实际渲染顺序由 `SettingsWorkspace` 中 `SettingsSection` 的排列决定，当前为连接、资源、实例、通知、外观、个人名片、实时预览、组件更新。
- 页内目录 `SettingsSectionNav` 仅在 `xl` 显示并 sticky 于 `--layout-content-sticky-top`；目录列表使用左侧 1px 边框，链接 `min-h-8`、`border-l-2`，当前项 `border-primary font-medium text-foreground`，其余 `border-transparent text-muted-foreground`；不设可见标题、图标、描述或胶囊底。
- 多行卡片通过 `CardContent.app-stack-card` 提供 `0.875rem` 间距（`ConfigEditorCard` 与 `SettingsUpdatesPanel`）。

## 页面与面板

- 页面由 `SettingsWorkspace` 组合上述区块；连接/资源/实例/通知/个人名片/实时预览面板各自持有草稿与反馈，同时挂载互不覆盖。
- 连接/资源/实例/个人名片/实时预览草稿统一走 `ConfigDraftOwner` + `useAutoSave`（防抖、失焦/隐藏/卸载冲刷）；通知配置沿用应用级 `user-config` 协调器的 `notifications` 通道（模型、适配器与 API 归 settings 域），由协调器负责串行提交与本地未确认草稿；连接与实例选项读/写当前 profile（`connection` 与 `instanceOptions`），资源源读/写 `/config/maintenance` 的 `resourceSource`。页面不直接访问 API、Query、状态所有者或 localStorage；切换 profile 时按 UUID 重建对应草稿所有者并释放旧命令。
- 设备命令 `DeviceConnectionOwner` 不进入 Query、不自动重试，查找与测试各自独立且可并行，每条命令链同一时刻一条在途；Activity 隐藏/卸载取消本地等待但不撤销服务端动作。`DeviceConnectionPanel` 的“查找设备”调用 `GET /api/device/discover`（携带当前连接草稿的 `adbPath`/`address`/`preset`/`clientType`），展示 ADB 设备、本地模拟器端口与 Waydroid/PlayCover 运行时发现项，选择后回填 `adb_path`/`address` 并测试；服务端发现不启动运行时或改设备状态。`DeviceConnectionPanel` 的“测试连接”调用设备对账与 Core 连接（`POST /api/device/reconcile` + `/api/device/connect`），结果用固定通知 id 展示；连接表单另提供 `runtime_start`（`auto`/`manual`，默认 `auto`）与 `runtime_stop`（`never`/`onCloseDown`）下拉，仅在连接预设为 Waydroid/PlayCover 时显示。
- 组件更新与自动更新各自订阅、互不重渲染：`ComponentUpdatePanel` 按自动更新、检查更新、MaaCore 渠道、MaaCore 当前版本、游戏资源当前版本（显示原始版本号）、LPN 版本（开发环境为 `dev`，构建时取根 `package.json` 版本）排列；保存 Core 渠道（`config/maintenance.coreChannel`），通过 `POST /api/maintenance/check-update` 手动检查更新，结果仅保存在当前组件会话（刷新或重新挂载后默认无更新图标），并在 Core/资源两行常驻固定图标槽位中仅在确认可更新时显示更新按钮；更新提交 `core-update`/`resource-update` 维护 Job，轮询 `GET /api/maintenance/diagnostics` 恢复活动 Job 并按阶段与可选 `progressPercent` 显示确定或不确定进度环，悬停、聚焦或点击槽位可取消（`POST /api/maintenance/cancel`），仅由 `succeeded`/`failed`/`canceled` 终态收敛并用 toast 反馈，成功后即时更新所在行版本与图标（Core 成功同时更新资源行）；不提供 CLI 更新、最近任务行、资源就绪徽标或底部更新按钮。`AutoUpdateConfigPanel` 编辑维护文档 `autoUpdate` 的 `enabled`、`updateCore`、`updateResource` 与 `warnOnFailure`：启用后展示“更新 MaaCore”“更新游戏资源”与“更新失败时通知”，服务端每 6 小时检查，仅在无活动 Run 或维护 Job 时触发；更新 MaaCore 会同步资源，仅开启更新游戏资源时执行资源 Job。时间点设置已移除；资源卡片不再提供自动更新或失败告警控件，Git 固定使用系统 `git`。
- `OperatorIdentityPanel` 读取 `/config/ui` 与 `/data/operators`，自动保存 `displayName`/`operatorId`/`signature`；空白 `displayName` 显示所选干员名称，空白 `signature` 回退默认台词“今天也请多指教”。保存成功调用 `invalidateDailyOperatorQuote()` 派发 `lpn-operator-quote-updated`，侧栏头像/名称/签名立即刷新。`PreviewConfigPanel` 自动保存 `/config/preview` 的默认模式（关/快照/实时）与快照间隔（1–60 秒）；浏览器本地 `preview-storage` 优先于服务端默认值。
- `NotificationConfigPanel` 读写 `/api/notifications`：渠道顺序固定 Feishu（`appId`/`appSecret`/`chatId` 或 `openId`/`msgType`/开关）在前、Telegram（`botToken`/`chatId`/开关）在后；开关与选择立即提交，文本输入 300ms 去抖并在失焦/页面隐藏/卸载时冲刷，无手动保存按钮与保存状态。加载中显示 Loading，读取/保存失败由 `ConfigEditorCard` 与 `useConfigDraftPanel` 呈现页内错误与固定 id toast，保存成功静默；可对单渠道发送测试消息，测试结果走固定 id toast；未知扩展字段保留，凭据只存服务端且不日志回显。

## 服务端契约与错误处理

- 连接/实例 PUT `/api/profiles/{id}` 为部分更新并合并 `connection`/`instanceOptions`：省略的 top-level 字段保留原值，省略的连接字段（含 `preset`/`runtimeStop`/`autoReconnect`/`legacyPreset` 等）保留原值，未知连接字段与实例选项原样保留，`instanceOptions` 按 key 合并而非整份替换；失败返回 problem+json。创建 profile 仍为未提供的连接字段补默认值。删除 profile 不带 `deleteData` 时只删除配置及引用该配置的计划，保留 TOML、`data/profiles/<id>/`、训练队列、每日标记与 SQLite 账户数据；`deleteData=true` 并同时 `confirmDeleteData=true` 时在删除 profile 的同一 SQLite 事务中删除该 profile 的 `drop_records`/`recognition_snapshots`/`copilot_progress`，事务提交后清理训练队列/每日标记、旧账户文件与 TOML；清理失败记录日志并写入响应的 `pendingCleanup`，供前端提示手动清理。资源/维护配置 PUT `/api/config/maintenance` 使用 revision 乐观并发，遇 `config.revision_conflict` 自动重读重试（最多 3 次），凭据字段保存后只回显状态不回显明文。
- 连接草稿保存失败在卡片内 `InlineAlert` + 带重试 action 的 error toast；自动保存成功与 superseded 静默；个人名片与预览默认配置自动保存失败页内示错并提供重试，保存成功静默；预览保存失败不改变已保存状态；通知配置读取失败在卡片内提供“重新读取”并发送全局错误 toast，保存失败在卡片内与固定 id toast 提供重试。
- Core/资源更新并发返回 409 `maintenance.update_in_progress`；检查或更新失败只用 toast 提示而不增加常驻错误行或警告标记；Job 失败保留旧 active 指针；成功提示并在服务进程内重载后即时更新行版本；取消接口返回 409 `maintenance.no_active_job`/`maintenance.job_mismatch` 时重读诊断并按终态收敛。Core 渠道保存与组件更新互不假设同步完成。
- 设置页只提示预览状态，不在浏览器安装/启动/停止预览服务或设备 Agent；实时预览由服务端内置，会话失败在页面显示明确错误，快照模式始终可用。
- 组件更新失败时是否发送外部通知由维护文档 `autoUpdate.warnOnFailure` 决定（自动更新与手动更新共用同一失败文案）；取消 Job 不算失败且不发送，通知发送失败只记日志，不改变维护 Job 终态、错误响应或页面 toast；同一 Job 失败只通知一次。

## 验证边界

表单保存、profile 切换、身份刷新、维护 Job 检查、轮询与取消以及设备对账/连接需在浏览器与真实服务核对；真实 Core 下载/资源同步需外网与本地参考数据，真实预览实时画面需已授权 ADB 设备与服务端内置 scrcpy-server（快照模式只依赖 ADB 截图）；通知配置自动保存与测试发送可在浏览器与真实服务核对，真实发送需有效渠道凭据。临时脚本不构成回归测试。
