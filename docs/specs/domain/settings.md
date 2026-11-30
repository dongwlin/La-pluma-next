# 设置

本域拥有设置页的区块组合、配置草稿与保存、设备命令、系统资源读取、组件更新与自动更新。执行 Run、Query 与失效的通用契约见[执行身份与生命周期](../../architecture/execution.md)与[前端数据层](../../architecture/data.md)。

## 页面与面板

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳与工作区 | `ConfigManager`、`SettingsWorkspace` | 页面不导入 API、Query、领域所有者或 localStorage |
| 区块顺序与锚点 | `model/settingsSections.ts`、`SettingsSection` | 六个区块同时渲染，三个配置面板始终挂载 |
| 页内目录与滚动定位 | `useSettingsSectionNavigation`、`SettingsSectionNav` | 唯一调用点在工作区；当前区块由滚动位置派生；目录项用 `aria-current="location"` |
| 三个配置面板 | `ConnectionConfigPanel`、`ResourceSourcePanel`、`InstanceOptionsPanel` | 各自持有草稿与反馈，同时可见时互不覆盖 |
| 设备面板与查找弹窗 | `DeviceConnectionPanel`、`DeviceConnectionDialog` | 面板常驻；滚动与目录跳转不卸载、不取消命令 |
| 更新卡片 | `SettingsUpdatesPanel`、`AutoUpdateConfigPanel`、`ComponentUpdatePanel` | 自动更新与组件更新各自订阅，互不重渲染 |
| 目录卡片 | `ConfigDirectoryPanel` | `settings/config-directory` 的唯一观察者 |
| 自动保存调度 | `useAutoSave` | 600ms 防抖；失焦、Activity 隐藏、卸载与 `pagehide` 冲刷；不持有草稿 |

订阅隔离：connection 草稿编辑只重渲染连接面板及其内设备面板；设备/连接测试状态只重渲染设备面板与弹窗；版本与组件更新状态只重渲染 `ComponentUpdatePanel`；自动更新状态只重渲染 `AutoUpdateConfigPanel`；目录状态只重渲染目录卡片。各面板通过 `notify` 发全局提示，不订阅通知正文。

区块导航与草稿生命期：滚动/目录跳转只改变高亮与滚动位置，不重建 Query、不清空草稿；Activity 隐藏清理导航与设备命令，草稿、设备结果与保存状态保留在模块级 owner；真正卸载后重新计算首屏与滚动位置。MAA 运行中资源源表单只读，运行状态来自 `useStatusStore` 的 `isRunStatusBusy` 投影，服务端租约仍是最终防线。

设备命令的取消边界：`useSettingsDeviceConnection()` 只订阅与转发动作；`SettingsWorkspace` 的 `useDeviceConnectionActivityCleanup()` 只在 Activity 隐藏或页面卸载时 `cancelAll()`。查找弹窗关闭只取消查找链；滚动、目录跳转、地址输入变更都不取消在途测试。

错误反馈归属：连接读取/保存失败在卡内显示 `InlineAlert`（保存同时发带重试 action 的 error toast）；自动保存成功与 `superseded` 静默；设备查找反馈只在弹窗内；连接测试结果只走固定 id `settings-connection-test` 的 toast；目录失败在卡片内重试；自动更新与组件更新失败只走全局 toast，资源重试作为 toast action。

## 配置编辑与保存

| 区块 | 服务端资源 | 草稿所有者 | 保存 |
| --- | --- | --- | --- |
| `connection` | `settings/maa-config` Query | `ConnectionConfigOwner` | 自动保存 |
| `resource` | `settings/resource-source` Query | `ResourceSourceOwner` | 自动保存；MAA 运行中只读 |
| `instance` | `settings/maa-instance-options` Query | `InstanceOptionsOwner` | 自动保存 |

三个草稿共用一个 `ConfigDraftOwner` 实现，但各自持有 draft、persisted、revision、dirty、syncState、error、loaded、lastSavedAt。connection/instance 读写同一 MAA profile 的不同 section，resource 读写 `cli.toml` 的 `[resource]`；保存按 section 合并，两个表单不会互相覆盖。兼容存储键 `laPlumaConfigSection` 与 window 事件 `la-pluma-config-section` 只由 `model/configSection.ts` 拥有，页面不再据此决定渲染内容。

### 读取与草稿

- `getConfig(profileName, signal)` 校验 `{ connection, instance_options }`：已知 `connection` 字段出现时类型必须正确（`adb_path`/`address`/`config` 字符串，`auto_reconnect` 布尔），`instance_options` 出现时为对象；类型不合法返回 `INVALID_DOMAIN_PAYLOAD`。`preset` 由服务端归一别名、保存时校验。兼容旧版直接返回 connection 段的扁平载荷。
- 归一化保留未知字段并随保存原样回写；已知字段缺失或类型不合法时使用页面默认值（connection 为 `/opt/homebrew/bin/adb`、`127.0.0.1:16384`、`CompatMac`、`preset=ADB`、自动重连开启；实例为 MaaCore 默认值）。
- `auto_reconnect` 属于 MAA profile 的 `[behavior]`：服务端读取时并入 connection 视图，保存时写回 `[behavior]`，兼容旧版写在 `[connection]` 的值。
- `preset` 与 `touch_mode` 由服务端归一别名与大小写（`PlayTools`→`PlayCover`、`maatouch`→`MaaTouch`），页面只提供规范值；保存前服务端再次校验，非法值返回 400 `AGENT_CONFIG_PROFILE_INVALID`。
- 页面把 Query 快照交给 owner 裁决（`adoptServer`），不直接把 `query.data` 写进表单。

迟到读取：一次读取开始时 owner 记录 `{revision, dirty, saving}`；只有读取后无新编辑或保存、读取开始时无未保存草稿、无保存在途，且当前仍无保存与草稿时才采用服务端值。因此：

- `loaded=false` 时 `update()` 返回 `false`，控件禁用且不排程保存，首次响应总能按当前 revision 采纳。
- refresh 不覆盖未保存编辑；草稿干净时才采用服务端快照。
- 保存成功推进 revision，使保存前开始的读取即使更晚返回也失效。

自动保存：

- 文本输入停止 600ms 提交；开关/复选/下拉变更后立即冲刷；文本框失焦、Activity 隐藏、卸载与 `pagehide` 立即冲刷。
- `loaded=false` 不保存；读取失败显示卡内错误与“重新读取”，不排程；`revision=0`（无用户编辑）不提交，避免把默认值写回。
- 同一时刻只允许一次保存；保存期间可继续编辑。响应返回时只有 revision 未变才视为已保存，否则返回 `superseded`，静默保留新草稿，后续排程提交最新值。
- 成功清除 dirty、更新 persisted 与 lastSavedAt、推进 revision，不发提示；失败保留草稿与 `failed`/`error`，卡内 `InlineAlert` + 带“重试保存”的 error toast；下一次编辑或显式重试继续提交。
- 资源源保存受执行租约约束：运行中只读并暂停自动保存，任务结束后脏草稿自动补交。
- 服务端只返回成功信封、不回写 profile；页面按已发送快照确认，不伪造服务端归一化结果。

读取失败：初始失败（无 Query 数据）在面板显示 `role="alert"` 与全局通知（`连接配置读取失败: …` 等），提供“重新读取”调用同一 Query 的 `refetch`；已有数据后的后台 refresh 失败不打断编辑、不重复通知。

实例选项：字段为触控模式（`Adb`/`MiniTouch`/`MaaTouch`/`MacPlayTools`/`MaaFwAdb`）、`deployment_with_pause`、`adb_lite_enabled`、`kill_adb_on_exit`；保存只提交 `{instance_options}`；缺 section 时按 MaaCore 默认值展示，未知字段原样保留。

资源源：管理来源、自动更新与失败告警开关。Git 表单保存时沿用已有分支配置；MirrorChyan 用 `cdkKind` 显示已保存凭据形态，`clearCdk` 显式写回 `cdk=false`。保存请求里的空白凭据表示保留服务端已保存值，新值替换为明文；页面从不接收或渲染已保存明文凭据。保存成功后重读同一 Query，以服务端归一化结果覆盖草稿并清空凭据输入框。CDK 聚焦期间只改草稿不排程，失焦立即提交。

## 设备连接与系统资源

设备发现、连接测试与打开目录是有副作用的显式命令，不进入 Query；版本与配置目录是只读 Query。

| 能力 | 所有者 | 形态 |
| --- | --- | --- |
| 设备发现 | `DeviceConnectionOwner.discovery` | `GET /agent/actions/discover-devices?adbPath=…` |
| 连接测试 | `DeviceConnectionOwner.test` | `POST /agent/actions/test-connection` |
| 版本 | `settings/version` Query | `getVersion(signal)` |
| 配置目录 | `settings/config-directory` Query，目录卡片为唯一观察者 | `getConfigDir(signal)` |
| 打开目录 | `useSettingsConfigDirectory().open()` | `POST /agent/actions/open-config-directory` |

设备命令状态：

- `discovery.phase` 为 `idle`/`running`/`succeeded`/`failed`/`cancelled`，只控制“查找设备”禁用态与弹窗 loading；`discovery.devices` 把 `devices` 与 `candidates` 按响应顺序拼接，查找中保留上一次列表；`searched` 只在实际完成后为 true，取消不算完成。
- `test.phase` 同上；`test.address`/`success`/`message` 是最近一次目标与结果；`test.draftRevision` 记录发起时草稿版本，`test.superseded` 表示测试期间草稿已推进，结果仍通过 toast 展示但不代表当前表单目标。
- 两条链各自只有一次在途请求，重复发起同一类操作会 abort 旧请求，旧响应不写状态并返回 `cancelled`；一个操作的进行或失败不改写另一个的 loading。
- 取消不展示为失败；`AbortError` 不写入 message/error。
- 设备行只接受非空 `address`；未知 `state`/`source` 回退 `unknown`/`adb`，坏条目跳过。内层 `success=false` 是领域失败，归一后的设备仍展示；HTTP/API 信封失败清空设备；传输失败使用 `查找设备失败: …`。连接未建立但请求完成仍是已完成结果（`phase=succeeded`、`test.success=false`），以 error toast 反馈。
- 查找反馈只在弹窗内；弹窗关闭取消在途查找。连接测试结果只走 `settings-connection-test` toast，面板用 ref 记住已提示结果，Activity 恢复不重复提示。

查找弹窗与选择：点击“查找设备”同时打开弹窗并发起查找；关闭（X/Esc/遮罩）取消在途查找；再次打开重新查找。选择设备时读取点击时的最新草稿，设备自带 `adbPath` 时优先使用，否则沿用草稿的 `adb_path`；通过 `ConnectionConfigOwner.update()` 只合并 `adb_path`/`address`，保留未知字段与其他字段，草稿未变化不推进 revision；记录新 revision 后启动连接测试，测试响应从不写草稿。

版本与目录：

- `versionQueryOptions()` 只接受 `cli`/`core`/`raw` 为字符串；坏的 `resource` 块归一为 `unknown` 与空字段，缺失 `resource` 时不显示资源行。
- `configDirectoryQueryOptions()` 同时接受 `{path}` 与旧的纯字符串，空白路径视为 `contract` 失败。
- 版本读取失败静默，页面继续渲染；更新成功后由设置更新命令调用 `useSettingsVersion().reload()`（`invalidateQueries` 同一 key）。
- 目录首次读取显示“正在读取目录...”；从未成功且失败时显示原因与“重试”；后台刷新失败保留最近成功路径。
- 打开目录成功提示“已打开配置目录”，失败提示原因，不触发 Query 重取。

Activity 隐藏或页面卸载会 abort 两条设备链的本地等待，但不调用服务端停止、不撤销已发生的探测/`adb connect`；已完成结果保存在模块级 owner，恢复后继续展示、不自动重发。

## 组件更新与自动更新

| 能力 | 所有者 | 形态 |
| --- | --- | --- |
| core 更新/渠道切换/CLI 更新/资源热更新 | `SettingsUpdateOwner` | 显式 POST 创建服务端 Run；共用一条在途槽位，按 `runId` 等终态；不进入 Query |
| 更新 Run 观察与停止 | `updateRunPort` | 采纳 `runId`、等待终态、解除身份、按目标停止；复用执行控制器 |
| 更新后版本同步 | `useSettingsUpdates` 调用 `useSettingsVersion().reload()` | `invalidateQueries` 同一 key |
| 更新后跨域失效 | 同一 hook | 推进图标 epoch 并发布资源作用域（`cause:'resource-update'`） |
| 自动更新草稿与完整提交 | `AutoUpdateConfigOwner` | 模块级草稿；自动保存 = 写 user config + 应用调度 |
| 自动更新归一化与时间校验 | `model/configNormalization.ts` | 纯函数 |

四条更新命令与自动更新保存都是写入：没有 Query mutation，也没有 AbortSignal；失败不循环重试，只在下一次编辑或显式“重试保存”时再提交。用户取消页面或 Activity 隐藏只停止观察，不撤销已提交写入。提交 `waitForCompletion:false` 在取得执行权后返回 `runId`，Run 终态前保持 `running`；“停止更新”按该 `runId` 发送停止，停止返回只代表意图已记录，命令仍等待终态。旧同步响应没有 `runId` 时按原语义立即完成，不伪造身份。

### 组件更新

`SettingsUpdateOwner` 只有一个 `running` 槽位：`core`、`core-channel`、`cli`、`resources` 或 `null`。

- 任意命令运行期间再次发起（含同一命令）返回 `ignored`，不发第二个请求；页面禁用全部更新按钮，只让实际运行的按钮显示 loading，并显示“停止更新”。
- 开始运行时清空 owner 反馈（CLI 除外）；成功 `succeeded`，失败 `failed`，被停止 `canceled`；Run 中断或记录失效按未知处理，不写成成功。
- 失败不自动重发。core/资源热更新部分失败时 `resourceRetry=true`，error toast 显示“重试资源同步” action，仍是用户显式动作。
- 等待终态只由服务端结算，没有前端本地时限：控制器 `identity=unknown`（按 `runId` 查不到）时按未知结算、写“无法确认更新结果”、清空槽位并解除身份；Run 仍活动时继续观察并保留停止入口。刷新后 `observeTrackedRun` 从持久化身份恢复本域更新，重新占用槽位。
- 寿命不跟随页面：Activity 隐藏或页面重挂载不取消在途命令。

失败与重试：

| 结果 | 全局提示 | 资源重试 |
| --- | --- | --- |
| core/渠道切换成功 | 服务端文案或 `MaaCore 和资源已更新` | 否 |
| 成功但 `channelPersisted===false` | 明确“已更新，但渠道配置未能持久化” | 否 |
| core/渠道切换失败且 `failedStep==='resources'` 或 `coreUpdated===true` | 服务端文案 + 重试 action | 是 |
| core/渠道切换其它失败 | 服务端文案 | 否 |
| CLI 成功/失败 | `MAA CLI 更新成功` / `更新失败: …` | 否 |
| 资源热更新失败（含内层、网络） | 服务端/本地文案 + 重试 action | 是 |
| 资源热更新并发冲突（409 `AGENT_MAA_RESOURCE_UPDATE_IN_PROGRESS`） | 已有更新提示 + 重试 action，首个结束后重试 | 是 |
| 更新被停止 | `更新已取消` | 否 |
| Run 中断/记录失效 | `无法确认更新结果…` | 资源热更新为是 |

更新 MaaCore 时比较已保存渠道与已装版本推断的渠道（`resolveCoreChannel`，区分 stable/beta/alpha）：不同则把目标渠道传给 update-core，服务端走 `install <channel> --force` 并回写；相同则不传版本，走 `maa update`。成功载荷的 `steps` 由实测状态派生，`channelPersisted` 标记渠道是否写入 `cli.toml`；为 false 时更新仍算成功，但文案必须说明未持久化，不得声称已切换。

成功后：资源变化推进 `laPlumaItemIconVersion` 并按[失效端口](../../architecture/data.md#共享资源归属与失效端口)发布 `catalog`、`materials`、`training-plan`、`dashboard-snapshot`（`cause:'resource-update'`）；CLI 更新只失效 `settings/version`，不推进 epoch、不发布资源作用域。完成提示在 Run 终态时立即发出，版本重取与失效随后执行，按钮先恢复可点。失败与取消不发布失效。

### 自动更新

`AutoUpdateConfigOwner.load()`：

1. 读取服务端 `auto-update` 并归一化。成功时采用，`dirty=false`，清除读取/保存反馈，并把副本写入本地键 `autoUpdateConfig`（编辑过的草稿不采用、不覆盖）。
2. 服务端失败时读取本地 `autoUpdateConfig`：可归一化时作为草稿（`dirty=true`）并给出 warning（文案区分“服务端失败 + 本地回退”与“仅本地回退”）。回退草稿 `revision=0`，挂载时不自动提交。
3. 本地 JSON 损坏时给出解析原因，不伪造草稿。
4. 服务端成功但载荷不可归一化时按无服务端错误走本地回退；没有本地草稿时保持默认值、不提示。

读取守卫：`load()` 记录开始时的 revision 与 touched；读取期间出现编辑或确认保存时，迟到响应不写草稿。页面真正挂载读取一次，Activity 隐藏/恢复不重读，真正重挂载会重读：未保存草稿不被覆盖，确认保存后的读取可采用服务端副本。

`update(patch)`：内容与当前草稿完全一致时忽略，不推进 revision、不写本地、不排程；变化时 `dirty=true`、清空反馈、推进 revision，并立即写本地 fallback（不代表服务端已确认）。

自动保存：时间输入停止 600ms 提交；开关/复选立即冲刷；失焦、Activity 隐藏、卸载与 `pagehide` 立即冲刷。首次 load 完成前不排程；本地回退 dirty（`revision=0`）不算用户编辑；`enabled && time` 不满足 `HH:MM`（`00:00–23:59`）时前置拦截、不发请求、只发固定 id 的 error toast；失败不循环重试，下一次编辑或“重试保存”再提交。

完整提交：`saveUserConfig('auto-update', config)` → `setupAutoUpdate(config)`；两段都成功且 revision 未变才写本地 fallback、清除 touched、推进 revision、`dirty=false`，成功不发 toast；保存期间出现新编辑返回 `superseded`，保留新草稿；配置已保存而调度失败返回 `failed`，提示 `自动更新设置应用失败: …`，配置不回滚，只发带“重试保存”的 error toast。owner 是模块级对象，Activity 隐藏或页面重挂载不中断已提交保存。

## 回归与关联

- 草稿裁决：三个配置区块的初始读取与 refresh 不覆盖未保存编辑，保存期间编辑返回 `superseded` 并由后续自动保存补齐；重置已移除。
- 实例只提交 `instance_options`，连接只提交 `connection`；资源源不发送空白凭据、`clearCdk` 写回 `cdk=false`、响应不回显明文。
- 设备命令取消跟随页面/Activity 而非区块可见性；查找与测试 loading 互不影响；测试期间编辑标记 `test.superseded`；选择回填保留未知字段与最新编辑。
- 更新互斥：单槽位重复发起返回 `ignored`，命令等待 Run 终态，停止只作用于本次 `runId`；core/热更新发布资源失效并推进图标 epoch，CLI 只重取版本；失败只走全局 toast，资源重试为 toast action。
- 自动更新：自动保存 = 写 user config + 应用调度，成功静默、失败可重试、非法时间不请求，跨 Activity 隐藏继续完成，迟到读取不覆盖编辑。
- 草稿隔离：connection/instance/resource 三个 owner 各自持有草稿与保存状态，三个 Query 同时读取；设备/更新/版本状态与全局通知不重渲染连接表单。
- 页内导航：六个区块标题、右侧目录、滚动高亮、锚点跳转与兼容事件由 `useSettingsSectionNavigation` 持有。

改动后在浏览器中人工核对页内导航、草稿保留、保存反馈与更新流程。
