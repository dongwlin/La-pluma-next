# 设置

本域拥有设置页区块组合、配置草稿与保存、设备命令、预览/身份配置、组件更新与自动更新；服务端字段见 [配置与跨平台支持](../../guides/configuration.md)。

## 页面与面板

- 页面由 `SettingsWorkspace` 组合 7 个区块：连接、资源、实例、外观、个人名片、预览、组件更新。连接/资源/实例/个人名片面板各自持有草稿与反馈，同时挂载互不覆盖。
- 草稿统一走 `ConfigDraftOwner` + `useAutoSave`（防抖、失焦/隐藏/卸载冲刷）；连接与实例选项读/写当前 profile（`connection` 与 `instanceOptions`），资源源读/写 `/config/maintenance` 的 `resourceSource`。页面不直接访问 API、Query、状态所有者或 localStorage；切换 profile 时按 UUID 重建对应草稿所有者并释放旧命令。
- 设备命令 `DeviceConnectionOwner` 不进入 Query、不自动重试，同一时刻一条在途；Activity 隐藏/卸载取消本地等待但不撤销服务端动作。`DeviceConnectionPanel` 的“查找设备”调用 `GET /api/device/discover`（携带当前连接草稿的 `adbPath`/`address`/`preset`/`clientType`），展示 ADB 设备、本地模拟器端口与 Waydroid/PlayCover 运行时发现项，选择后回填 `adb_path`/`address` 并测试；服务端发现不启动运行时或改设备状态。`DeviceConnectionPanel` 的“测试连接”调用设备对账与 Core 连接（`POST /api/device/reconcile` + `/api/device/connect`），结果用固定通知 id 展示；连接表单另提供 `runtime_stop`（`never`/`onCloseDown`）下拉，仅在连接预设为 Waydroid/PlayCover 时显示。
- 组件更新与自动更新各自订阅、互不重渲染：`ComponentUpdatePanel` 读取 `/api/maintenance/diagnostics`、保存 Core 渠道（`config/maintenance.coreChannel`）并提交 `core-update`/`resource-update` 维护 Job，然后轮询诊断直到终态；不提供 CLI 更新、任务取消或更换渠道热重载。`AutoUpdateConfigPanel` 只编辑 `enabled` 与 `updateCore`（服务端每 6 小时检查，仅无活动 Run/设备租约/维护 Job 时触发）；时间点设置已移除。
- `OperatorIdentityPanel` 读取 `/config/ui` 与 `/data/operators`，自动保存 `displayName`/`operatorId`/`signature`；空白 `displayName` 显示所选干员名称，空白 `signature` 回退默认台词“今天也请多指教”。保存成功调用 `invalidateDailyOperatorQuote()` 派发 `lpn-operator-quote-updated`，侧栏头像/名称/签名立即刷新。`PreviewConfigPanel` 读写 `/config/preview` 的默认模式（关/快照/实时）与快照间隔（1–60 秒）；浏览器本地 `preview-storage` 优先于服务端默认值。

## 服务端契约与错误处理

- 连接/实例 PUT `/api/profiles/{id}` 合并 `connection`/`instanceOptions`，失败返回 problem+json；资源/维护配置 PUT `/api/config/maintenance` 使用 revision 乐观并发，遇 `config.revision_conflict` 自动重读重试（最多 3 次），凭据字段保存后只回显状态不回显明文。
- 连接草稿保存失败在卡片内 `InlineAlert` + 带重试 action 的 error toast；自动保存成功与 superseded 静默；个人名片自动保存失败页内示错并提供重试，保存成功静默；预览保存失败提示 error 不改变已保存状态。
- Core/资源更新并发返回 409 `maintenance.update_in_progress`；Job 失败显示错误并保留旧 active 指针；成功提示需由部署侧重启（退出码 75），诊断卡显示最近 Job 阶段/版本/时间。Core 渠道保存与组件更新互不假设同步完成。
- 设置页只提示预览状态，不在浏览器安装/启动/停止预览服务或 Agent；默认弱口令仍可签发实时票据，仅在服务端状态与启动日志中提示迁移。

## 验证边界

表单保存、profile 切换、身份刷新、维护 Job 轮询与设备对账/连接需在浏览器与真实服务核对；真实 Core 下载/资源同步需外网与本地参考数据，真实预览实时画面需预装或外部 ScrcpyOverWebRTC 服务，快照模式只依赖 ADB 截图。临时脚本不构成回归测试。
