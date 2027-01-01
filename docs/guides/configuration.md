# 配置与跨平台支持

## 运行平台

服务端是纯 Go 程序（`CGO_ENABLED=0`），支持 Linux、macOS 与 Windows；MaaCore 通过 purego 在运行时加载动态库。ADB 与 MaaCore 的可用性取决于部署环境，不由浏览器配置替代。

MAA 目录与 Core 路径由环境变量和平台默认值解析，路径锚定服务端进程与配置，不依赖浏览器位置：

| MAA 目录 | macOS | Linux（XDG） | Windows |
| --- | --- | --- | --- |
| 配置 `MAA_CONFIG_DIR` | `~/Library/Application Support/com.loong.maa/` | `$XDG_CONFIG_HOME/maa/`，缺省 `~/.config/maa/` | `%APPDATA%\maa\` |
| 数据 `MAA_DATA_DIR` | 同配置目录 | `$XDG_DATA_HOME/maa/`，缺省 `~/.local/share/maa/` | `%LOCALAPPDATA%\maa\` |

- `LA_PLUMA_CORE_DIR` 指定 Core 动态库目录或文件；未设置时取 `MAA_DATA_DIR`；`LA_PLUMA_RESOURCE_DIR` 指定含 `resource/` 的资源根，未设置时跟随 Core 目录。在线更新使用 `<LA_PLUMA_DATA_DIR>/core-active.json` 与 `resource-active.json` 指向版本目录，显式环境变量作为无 active 指针时的回退；`MAA_STATE_DIR` 仅在显式设置时归一为绝对路径，不用于定位业务数据。
- 应用状态根目录 `LA_PLUMA_DATA_DIR` 默认相对当前工作目录的 `data/`（容器为 `/app/server/data`），包含状态数据库、迁移备份/报告、日志、结果外置文件、配置、`cache/reference/` 参考数据缓存与活动表缓存；运行期不生成 profile TOML，旧 TOML 只作为迁移/导入的只读输入（显式删除 profile 数据时清理）。
- 参考数据（`materials.json`、`material-formulas.json`、`operator-materials.json`、`penguin-drop-data.json`）无需部署侧准备：服务端首次读取时按需从 GameData 与企鹅物流上游拉取原始数据、在内存转换并原子缓存到 `<LA_PLUMA_DATA_DIR>/cache/reference/`；缓存默认 24 小时，缺失或过期时刷新，上游失败时保留旧缓存并进入短暂退避，上游不可用且无缓存时养成与掉落页面为空或显示警告。两组上游基址可分别用 `LA_PLUMA_GAMEDATA_BASE_URL`（默认 `https://raw.githubusercontent.com/Kengxxiao/ArknightsGameData/master/zh_CN/gamedata/excel`）与 `LA_PLUMA_PENGUIN_BASE_URL`（默认 `https://penguin-stats.io/PenguinStats/api/v2`）覆盖为镜像或自建代理；也可在「配置 → 组件更新 → 参考数据」点击「刷新」或由 admin 调用 `POST /api/maintenance/reference/refresh` 强制刷新。活动表 `StageActivityV2.json` 无需部署准备：本地（数据目录、`reference/` 或资源目录）存在时优先覆盖，否则服务端自动从 MAA 活动表 URL 拉取并缓存到 `<LA_PLUMA_DATA_DIR>/cache/StageActivityV2.json`；`LA_PLUMA_ACTIVITY_URL` 可覆盖在线地址，刷新失败时保留旧缓存或标为过期/不可用。
- 图标与头像通过同源 `/game-assets/` 提供；显式 `LA_PLUMA_GAME_ASSET_DIR` 时读其物品/头像目录，否则读资源模板目录；来源缺失时按资源元数据与兼容头像回退，具体别名映射以代码为准。
- 配置目录、Core/资源/资源资产与 HTTPS 路径的相对值按服务端工作目录解析为绝对路径；CLI 子命令的目录参数同样归一为绝对路径。实时预览不再读取或创建外部预览服务工作目录，固定版本 scrcpy-server 内嵌在服务端二进制中，媒体 UDP 端口默认 `50000`（`LA_PLUMA_PREVIEW_UDP_PORT` 可覆盖）。

## 执行配置与连接

设置页按当前执行配置（profile）保存连接与实例选项到服务端 SQLite，不再读写 TOML；旧 profile 目前仅通过服务端导入候选与导入接口转为 UUID profile，前端未提供导入候选入口。

| 配置 | 设置页 | 说明 |
| --- | --- | --- |
| ADB 路径 / 连接地址 / 平台配置 / 连接预设 | 是 | 保存在 profile 连接配置，供设备发现、对账、Core 连接与 Run 执行使用 |
| 运行时启动时机 | 是 | `auto`（默认）在对账时按需拉起 Waydroid/PlayCover 运行时，`manual` 只探测不拉起；仅 Waydroid/PlayCover 预设显示并生效 |
| 运行时停止时机 | 是 | `never`（默认不主动停止）或 `onCloseDown`（CloseDown 步骤结束后停止）；仅 Waydroid/PlayCover 预设显示并生效 |
| 自动重连 | 是 | 默认开启；关闭时 Core 发出离线确认会按既有停止流程结束当前 Run，开启时不额外停止或强制重连 |
| 实例选项 | 是 | 触控模式、部署暂停、ADB Lite、退出时结束 ADB 等，未知字段保留 |
| 资源源（Git/本地/MirrorChyan、CDK、检查间隔） | 是 | 保存在维护配置；Git 使用系统 `git`，本地源路径须在服务端可见，CDK 支持明文/环境变量/命令/关闭，凭据只存服务端；MirrorChyan 检查间隔默认 600 秒，0 表示每次检查都执行 |
| Core 更新渠道与组件更新 | 是 | 渠道或显式版本；支持手动检查更新与切换前取消，维护任务成功后在进程内重载 Core/资源，失败保留旧版本或降级 |
| 参考数据 | 手动刷新 | 服务端按需在线拉取并缓存；组件更新卡片显示状态与上次更新时间，刷新强制重新拉取两组上游并失效养成/统计相关缓存 |
| 自动更新 | 是 | 启用、检查间隔、更新 Core、更新资源、失败通知；默认关闭。服务端按配置间隔在无活动 Run/维护任务时触发，到点遇忙则跳过本次；开启更新 Core 会同步资源，仅更新资源时执行资源任务；失败写错误不重试，开启失败通知时向已启用渠道发送 |
| 通知渠道 | 是 | 飞书在前、Telegram 在后；自动保存并可发送测试消息；只做出站通知，不提供 Telegram 入站命令；顶层与渠道开关同时启用时自动发送 Run 终态（成功/失败/中断，停止不发送）与计划链摘要，组件更新失败按配置发送 |
| 个人名片 | 是 | 显示名、所选干员与签名；空白显示名显示干员名称，空白签名回退默认台词；自动保存后侧栏名片即时刷新 |
| 预览默认模式 | 是 | 关/快照/实时，默认快照；快照间隔 1–60 秒，默认 10 秒；浏览器本地预览偏好优先 |

## ADB 设备操作

- ADB 路径可以是绝对路径、命令名（如 `adb`、`adb.exe`）或相对路径；服务端在设备发现、对账、连接、截图、预览与 Core 连接前解析为绝对路径，找不到或不可执行时返回明确错误。PlayCover 忽略 ADB 路径且不要求本机 ADB。
- 配置连接后，服务启动时后台自动对账并按短间隔重试；也可通过“测试连接”或 API 手动对账后再触发 Core 连接。对账成功前 readiness 为未就绪且调度触发关闭；创建 Run 不要求先手动对账，执行前按 profile 确保连接。
- Waydroid/PlayCover 预设由服务端在 Run 执行前按需拉起并解析运行时地址；运行时已就绪时复用，非对应平台或启动失败按执行失败处理。对账时是否拉起由运行时启动时机决定；对账以 ADB 探活/截图或运行时状态判定，不调用 Core。运行时停止由运行时停止时机控制，对账/连接/服务器退出不触发运行时停止。
- “查找设备”返回 ADB 设备、常见本地模拟器端口与当前平台的 Waydroid/PlayCover 运行时发现项；只回填地址与 ADB 路径，不启动运行时或改设备状态。
- 实时预览与快照只读取设备截图与 ADB，不占用设备执行权；实时预览会用 profile 的 ADB 配置临时部署内嵌 scrcpy-server 并管理隧道/进程，设备未授权或离线时返回明确错误；截图失败不影响 Run 终态。

## 日常任务与资源维护

Go 服务端直接向长期存活的 MaaCore 会话追加任务；任务参数以 Core 参数执行，不经过命令行字符串拼接。Fight 的用药/碎石参数非零需显式资源消耗许可与 admin 权限；养成设置中的用药/碎石在应用计划与智能关卡刷新时写入作战任务参数（含 0 值）。队列变更自动同步已绑定作战任务的智能关卡，计划/流程成功结算后按队列与自动切换设置刷新或推进目标（详见[养成](../specs/domain/training.md)）。

Core 与资源在线更新通过设置页或 API 触发维护任务：同一时刻只允许一个任务，下载阶段可暴露进度，取消仅在切换前真正生效；成功后在进程内重载 Core/资源，失败保留旧版本或进入 Core 不可用降级态。资源 Git 同步与 Core 下载由服务端执行，容器内需保证网络与目录可写。任务参数、资源消耗、维护与通知的服务端细节见[后端外部集成](../architecture/backend-integrations.md)。
