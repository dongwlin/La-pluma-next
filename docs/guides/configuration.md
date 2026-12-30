# 配置与跨平台支持

## 运行平台

服务端是纯 Go 程序（`CGO_ENABLED=0`），支持 Linux、macOS 与 Windows；MaaCore 通过 purego 在运行时加载动态库。ADB 与 MaaCore 的可用性取决于部署环境，不由浏览器配置替代。

MAA 目录与 Core 路径由环境变量和平台默认值解析，路径锚定服务端进程与配置，不依赖浏览器位置：

| MAA 目录 | macOS | Linux（XDG） | Windows |
| --- | --- | --- | --- |
| 配置 `MAA_CONFIG_DIR` | `~/Library/Application Support/com.loong.maa/` | `$XDG_CONFIG_HOME/maa/`，缺省 `~/.config/maa/` | `%APPDATA%\maa\` |
| 数据 `MAA_DATA_DIR` | 同配置目录 | `$XDG_DATA_HOME/maa/`，缺省 `~/.local/share/maa/` | `%LOCALAPPDATA%\maa\` |

- `MAA_STATE_DIR` 当前没有平台默认解析，仅在显式设置时按服务端工作目录归一为绝对路径；服务端不依赖它定位业务数据。
- `LA_PLUMA_CORE_DIR` 指定 Core 动态库目录或文件；未设置时取 `MAA_DATA_DIR`；`LA_PLUMA_RESOURCE_DIR` 指定含 `resource/` 的资源根，未设置时跟随 Core 目录。在线更新使用 `<LA_PLUMA_DATA_DIR>/core-active.json` 与 `resource-active.json` 指向版本目录，显式环境变量作为无 active 指针时的回退。
- 应用状态根目录 `LA_PLUMA_DATA_DIR` 默认相对当前工作目录的 `data/`（容器为 `/app/server/data`），包含 `state.db`、迁移备份/报告、日志、结果外置文件、配置、reference 文件与在线活动表缓存。运行期不再生成或写入 `profiles/<uuid>.toml`；旧 TOML 仅作为迁移/导入的只读输入（显式删除 profile 且 `deleteData=true` 时清理该 profile 的旧 TOML）。
- 参考数据（`materials.json`、`material-formulas.json`、`operator-materials.json`、`penguin-drop-data.json`）由部署侧放到 `LA_PLUMA_DATA_DIR`、其 `reference/` 或资源目录；镜像不内置、仓库不提供抓取脚本，缺失时养成与掉落相关页面为空或显示警告。活动表 `StageActivityV2.json` 无需部署侧准备：本地（数据目录、`reference/` 或资源目录）存在该文件时优先作为覆盖，否则服务端自动从 MAA 活动表 URL 拉取并缓存到 `<LA_PLUMA_DATA_DIR>/cache/StageActivityV2.json`；`LA_PLUMA_ACTIVITY_URL` 可覆盖在线来源地址，刷新失败时保留旧缓存并标记过期。
- 图标与头像通过同源 `/game-assets/{kind}/{file}` 提供；显式 `LA_PLUMA_GAME_ASSET_DIR` 时读其 `item/`、`avatar/`（头像变体 `<id>_1.png`、`<id>_2.png`），否则读资源 `template/items` 与 `template/avatar`；两种来源都按资源 `gamedata/excel/item_table.json`（缺失或不可解析时回退 `item_index.json` 的 `icon`）双向解析 itemId 与 iconId 别名，未命中别名时仍按请求文件名直连。阿米娅升变形态 `char_1001_amiya2`、`char_1037_amiya3` 缺少独立头像文件时回退到 `char_002_amiya.png`，带 `_1`/`_2` 变体时保留变体后缀回退到对应 `char_002_amiya_1.png`/`char_002_amiya_2.png` 并最终回退基础头像；缺少变体文件时也可回退同 id 基础头像。`/game-assets` 声明同源资源策略。
- 配置目录、Core/资源/资源资产与 HTTPS 路径的相对值按服务端工作目录解析为绝对路径；`lpn-server core verify --dir/--resource`、`core install --dir` 与 `resource install --dir/--path` 的相对参数同样先归一为绝对路径。实时预览不再读取或创建本地 ScrcpyOverWebRTC 工作目录，固定版本 scrcpy-server 内嵌在服务端二进制中，媒体 UDP 端口默认 `50000`（`LA_PLUMA_PREVIEW_UDP_PORT` 可覆盖）。

## 执行配置与连接

设置页按当前执行配置（profile）保存连接与实例选项到服务端 SQLite，不再读写 TOML；旧 profile 目前仅通过服务端 `GET /api/profiles/import-candidates` 与 `POST /api/profiles/import` 导入为 UUID profile，前端未提供导入候选入口。

| 配置 | 设置页 | 说明 |
| --- | --- | --- |
| ADB 路径 / 连接地址 / 平台配置 / 连接预设 | 是 | 保存在 profile `connection`，供设备发现、对账、Core 连接与 Run 执行使用 |
| 运行时启动时机 | 是 | `connection.runtimeStart`：`auto`（默认，缺失时也按 `auto` 处理，对账时按需拉起 Waydroid/PlayCover 运行时）或 `manual`（对账只探测状态、不拉起）；仅在连接预设为 Waydroid/PlayCover 时显示并生效 |
| 运行时停止时机 | 是 | `connection.runtimeStop`：`never`（默认，不主动停止）或 `onCloseDown`（CloseDown 步骤结束后停止）；仅在连接预设为 Waydroid/PlayCover 时显示并生效 |
| 自动重连 | 是 | `connection.autoReconnect`：默认开启（缺失视为 `true`）；关闭时在 Core 发出 `OfflineConfirm` 子任务开始时停止当前 Run 并按既有停止流程进入终态，开启时不额外停止或强制重连 |
| 实例选项 | 是 | 触控模式、部署暂停、ADB Lite、退出时结束 ADB 等，保存在 `instanceOptions`；未知字段保留 |
| 资源源（Git/本地/MirrorChyan、CDK、检查间隔） | 是 | 维护 `config/maintenance/document.resourceSource`；Git 固定使用系统 `git`，不再保留 `backend`/libgit2 字段（旧数据读取归一化移除），本地源路径须在服务端可见；CDK 支持明文/`{env}`/`{cmd}`/关闭，凭据只存服务端，不回显于日志/错误；MirrorChyan `checkInterval` 默认 600 秒，0 表示每次检查都执行 |
| Core 更新渠道与组件更新 | 是 | `stable`/`beta`/`alpha` 或显式版本；支持手动检查更新与切换前取消；维护任务成功后在服务进程内重载 Core/资源；失败保留旧版本或进入 Core 不可用降级态 |
| 自动更新 | 是 | 维护文档 `autoUpdate.enabled`、`updateCore`、`updateResource`、`warnOnFailure`；旧 `resourceSource.autoUpdate`/`warnOnUpdateFailure` 归一化迁移到前两项并移除旧字段；默认关闭；开启后调度器每 6 小时在无活动 Run/无维护任务时触发维护 Job：`updateCore=true` 更新 Core 并同步资源（与资源同时启用时只跑 Core，单飞不并发），仅 `updateResource=true` 时更新资源；MirrorChyan 资源源按 `checkInterval` 新鲜度跳过自动检查，手动检查/更新不受间隔限制；失败写 `lastError` 不重试，手动更新在存在活动 Run 时同样拒绝；`warnOnFailure=true` 时组件更新失败向已启用通知渠道发送失败通知（取消不算失败） |
| 通知渠道 | 是 | 飞书（`feishu`）在前、Telegram（`telegram`）在后；配置更改自动保存并可向渠道发送测试消息；只做出站通知，不提供 Telegram Bot 入站命令；顶层与渠道开关同时启用时自动发送 Run 终态（成功/失败/中断，停止不发送）与计划链摘要通知，组件更新失败按 `autoUpdate.warnOnFailure` 发送 |
| 个人名片 | 是 | `/config/ui` 保存 `displayName`（默认空，空白时显示所选干员名称）、`operatorId`（默认 `char_002_amiya`，干员目录可用时校验存在，目录缺失/损坏时仅校验非空）与 `signature`（空白时回退默认台词“今天也请多指教”）；自动保存后侧栏名片立即刷新 |
| 预览默认模式 | 是 | `/config/preview` 保存 `defaultMode`（`off`/`snapshot`/`live`，默认 `snapshot`）与 `snapshotIntervalSeconds`（1–60，默认 10）；浏览器本地 `preview-storage` 偏好优先 |

## ADB 设备操作

- ADB 路径可以是绝对路径、命令名（如 `adb`、`adb.exe`）或相对路径；服务端在设备发现/对账/连接/截图、预览连接与 Core 连接前将其解析为绝对路径，找不到或不可执行时返回明确错误。PlayCover 忽略 ADB 路径且不要求本机 ADB。
- 在“配置 → 连接”填写 ADB 路径与地址后，服务启动时会后台自动对账并按 5 秒重试；也可用“测试连接”或 API 执行 `POST /api/device/reconcile`（ADB 探活与截图，`confirm` 可省略或传 `true`，显式 `false` 返回 422）再 `POST /api/device/connect` 触发 Core 连接。对账成功前 `/readiness` 返回 503 且调度触发关闭，但创建 Run 不要求先手动对账，执行时会按 profile 连接设备。PlayCover 预设的对账以运行时 TCP 状态为准（不执行 ADB 探活/截图），其 `device/screenshot` 与 ADB 预览端点返回 503。
- 对账（含启动后的自动重试对账；readiness 与调度准入依赖对账结果）在 Waydroid/PlayCover 预设且 `runtimeStart=auto` 时，若运行时尚未就绪则先实际拉起运行时并解析地址再置 `idle`；运行时已运行时不重复启动，运行时启动失败按对账失败处理并继续重试。`runtimeStart=manual` 时对账只探测状态、不启动运行时。
- 设备状态只有 `idle` 与 `unknown`：启动、Core 会话故障或未对账为 `unknown`；启动后自动对账重试，`device/connect` 成功后也会置 `idle`；会话故障会毒化 Core 并中断活动 Run，不自动重试。设备离线本身不自动翻转已对账状态。
- “查找设备”调用 `GET /api/device/discover`（要求 `execute` 角色，可带当前草稿 `adbPath`/`address`/`preset`/`clientType`），列出 `adb devices` 的在线/离线/未授权设备、常见本地模拟器端口，以及当前平台的 Waydroid（Linux）或 PlayCover（macOS）运行时发现项；选择结果只回填地址与 ADB 路径。
- Waydroid/PlayCover 预设由服务端在 Run 执行前按需拉起并自动解析运行时地址（不依赖 `runtimeStart` 的对账开关）：Waydroid 在 Linux 执行 `waydroid status`，未运行时 `waydroid session start` 并等待 ADB/IP，再使用 profile 配置的 ADB 执行 `adb connect` 并等待 `get-state=device`，连接使用 `Config=Waydroid` 与运行时 `IP:5555`；PlayCover 在 macOS 检查/启动 `clientType` 对应 App，默认地址 `127.0.0.1:1717`、忽略 ADB 路径、强制 `touch_mode=MacPlayTools`，并在首次连接时加载资源 `platform_diff/iOS`。运行时已就绪时复用，不重复启动；非对应平台或运行时启动失败会以 `execution.runtime_failed` 失败。
- 运行时停止由 profile `connection.runtimeStop` 控制：默认 `never` 不主动停止；`onCloseDown` 在本 Run 的 CloseDown 步骤结束后（不论成功/失败）停止 Waydroid 会话或退出 PlayCover 游戏 App。设备对账/连接/服务器退出不触发运行时停止。
- 实时预览与快照只读取设备截图与 ADB，不占用设备执行权；实时预览会通过 profile 的 ADB 路径与地址临时部署固定版本 scrcpy-server 并管理隧道/进程，设备未授权或离线时返回明确错误。截图失败不影响 Run 终态。

## 日常任务与资源维护

Go 服务端直接向长期存活的 MaaCore 会话追加任务；任务参数以 Core 参数（`type + params`）执行，不经过命令行字符串拼接。Fight 的 `medicine`/`stone` 默认 0，非零需显式 `allowResourceConsumption` 与 admin 权限。养成设置 `useMedicine`/`useStone` 在应用计划与智能关卡刷新时写入作战任务的 `medicine`/`stone`（含 0 值）；Fight `params.stages` 支持字符串或含 `stage`/`times`/`smart`/`pinned`/`trainingOperators` 的对象，计划编译按关卡展开为 Step 并保留标记。队列变更自动同步已绑定作战任务的智能关卡，`POST /api/training/sync` 可手动重试真实同步；计划/流程成功结束后按队列与 `autoSwitch` 刷新或推进目标。

Core 与资源在线更新通过“配置 → 组件更新”或 API 触发维护 Job（`queued`→`downloading`→`verifying`→`extracting`→`switching`→`reloading`→`succeeded`/`failed`/`canceled`）；同一时刻只允许一个 Job，下载阶段可返回 `progressPercent`（0–100），手动检查更新不下载，取消仅在 `switching`/`reloading` 之前生效并保留旧 active 指针；成功后在进程内重载 Core/资源，失败保留旧 active 指针或进入 Core 不可用降级态。资源 Git 同步与 Core 下载使用服务端 `git` 与 HTTP 客户端，在容器内执行时需保证网络与目录可写。

通知只做出站：飞书渠道使用企业自建应用（`appId`/`appSecret`，目标 `chatId` 或 `openId`，`msgType` 支持 `text`/`interactive`/`image`）；Telegram 使用 `botToken`/`chatId`。仅当通知文档顶层 `enabled=true` 且对应渠道 `enabled=true` 时发送，发送失败只记日志不回滚业务终态；自动事件包括 Run 终态成功/失败/中断（用户停止不通知）、计划链汇总摘要（含逐 profile 结果）与 `autoUpdate.warnOnFailure` 开启时的组件更新失败；终态 Run 与同一维护 Job 去重只通知一次。训练队列的 `notifyOnComplete` 当前仅保存设置，不触发通知。设置页/API 可发测试通知。
