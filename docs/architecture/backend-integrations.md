# 后端外部集成

本文件拥有 Go 服务端与 MaaCore、ADB、文件/参考数据、维护更新、通知及预览上游之间的边界、失败语义与兼容约束；具体命令与常量以 `apps/server/internal/adapters` 与 `internal/usecase` 代码为准。

## MaaCore 会话与执行

- `adapters/maacore` 通过 `packages/maa-go` 的 purego 绑定维护一个长期存活的 `Core`/`Session`：启动时 Open 一次并加载基础资源；首次连接 PlayCover 预设时向同一 Core 追加加载资源 `platform_diff/iOS`（缺失会令连接失败）；任务执行前按 profile 连接参数确保 Session 连接；不在每个 Run 创建/销毁 Core。Core 不可用（未安装、符号缺失、加载失败）由 `NewUnavailable` 占位并记录 warning，不阻止控制面启动，但 `/readiness` 503。生产路径不包含 fake Core。
- Core 回调只经绑定事件泵转成副本；`SessionFault` 会标记 Core 毒化、设备 `unknown`、中断活动 Run 且不自动重连/重试。Run 的 Core 任务串行：一次只 append/start 一个任务，成功来自 `TaskChainCompleted` 加 idle 屏障；重复/越级/非法事件不被当作终态。`SubTaskStart` 且 `details.task=OfflineConfirm` 时按当前步骤 profile 的 `connection.autoReconnect`（缺省 `true`）处理：`false` 复用现有停止流程（标记 `stopping`、调用 Core stop，最终让 Run 进入 `stopped`）；`true` 不额外停止或强制重连。
- 任务参数在 `usecase` 与 `domain/task` 归一化并校验（客户端类型、别名、枚举、数组、范围）；`POST /api/runs` 只接受 Core 任务类型，`UserDataUpdate`/`DepotMaintain` 等伪任务只经计划/任务流编译器展开。`Fight.medicine`/`stone` >0 需 admin 与显式 `allowResourceConsumption`，并记录资源消耗审计日志。
- Run 进度由 Core 事件流投影：Fight 关卡/理智/掉落、Recruit/Infrast/Mall/Award、Roguelike/Reclamation/BlackFlow、Copilot 条目与操作、OperProgress、SwitchTheme、Depot/OperBox；未观测字段缺省而不是伪造 0，终态只由 Run 状态机判定。投影细节归 `internal/usecase/projection_*.go` 与 `progress_build*.go`。
- 每 Run 结构化日志写入内存 ring 与 `<LA_PLUMA_DATA_DIR>/logs/<runId>.jsonl`；`logs` 保留 7 天/500 MB，不把大字段写数据库。`GET /api/logs` 无 cursor 返回最近 N 条匹配记录（来源顺序、窗口内由旧到新），有 `afterSeq`（cursor）时返回该序号之后的增量记录；JSONL 与内存 ring 语义一致。大 Run 结果外置到 `results/<runId>.json.gz` 并记录校验和，结果大小不改变终态。

## 设备与 ADB

- `adapters/adb` 执行 ADB 探活（`adb -s <address> get-state`）、截图（`exec-out screencap -p`）与设备发现（`adb devices` 与常见本地模拟器端口 TCP 探测），不持有 Run、租约或任务状态；ADB 路径/地址来自 profile 连接或环境默认值，命令名（`adb`/`adb.exe`）与相对路径经 `exec.LookPath` + `filepath.Abs` 归一化为绝对路径，不存在/不可执行返回明确错误。`packages/maa-go` 的 `Session.Connect` 仅对 `TouchMode=MacPlayTools`（PlayTools）显式允许空 `ADBPath`，普通 ADB 仍要求绝对路径；服务端对 PlayCover 连接传空 ADB 路径且不要求本机 ADB。
- `adapters/emulator` 管理 Waydroid/PlayCover 外部运行时：Waydroid 仅 Linux，执行 `waydroid status`、运行 `waydroid session start` 并等待会话 IP，再用 profile 配置的 ADB 执行 `adb connect IP:5555` 并等待 `get-state=device`，连接使用 `Config=Waydroid` 与运行时 `IP:5555`；PlayCover 仅 macOS，检查/启动客户端类型对应游戏 App，默认地址 `127.0.0.1:1717`、忽略 ADB 路径并强制触控模式 `MacPlayTools`。对账在 `connection.runtimeStart=auto`（缺省/缺失同 `auto`）且运行时未运行时调用 `Prepare` 启动并等待状态，已运行只探测不重复启动；`manual` 时只探测状态、不启动。Run 执行连接前仍按需准备运行时，已就绪时复用；CloseDown 步骤结束后按 profile `connection.runtimeStop=onCloseDown` 停止 Waydroid 会话或退出 PlayCover 游戏 App，默认 `never` 不停止，且 `runtimeStop` 语义不受 `runtimeStart` 影响。
- `usecase.DeviceService` 状态只有 `unknown` 与 `idle`：启动、Core 会话故障与未对账为 `unknown`；启动后后台自动对账并按 5 秒重试至成功，`POST /api/device/reconcile` 也可手动触发（ADB 预设解析 ADB 路径后做探活与截图并置 `idle`；Waydroid 按 `runtimeStart` 启动/探测运行时并取地址后探活与截图；PlayCover 按 `runtimeStart` 启动/探测运行时并以 TCP 状态判定，不要求 ADB、不执行 ADB 探活/截图；均不调用 Core），`POST /api/device/connect` 负责 Core 连接并在成功后置 `idle`；对账成功前 `/readiness` 503 且调度触发关闭，但 Run 创建与执行不要求手动对账（执行前按 profile 确保 Core 连接）。`GET /api/device/screenshot` 返回 PNG（`source=preview` 按请求 profile 取/抓取缓存快照；PlayCover 预设返回 503），PlayCover 的 ADB 设备预览同样返回 503。`GET /api/device/discover` 需要 execute 角色，汇总 `adb devices`、常见本地模拟器端口与当前平台的 Waydroid/PlayCover 运行时发现项，不启动运行时、不改设备状态。
- 设备执行权按解析后的连接地址派生的 `deviceKey` 分片（Waydroid 使用稳定的 `waydroid` key，PlayCover 使用解析后的 PlayTools 地址）；同一设备忙返回 409 `execution.busy` 且不消耗幂等键；不同 deviceKey 因单 Core 串行排队。执行连接解析优先 Run 快照/profile 的连接参数，其次当前 active profile；预设连接语义（Waydroid/PlayCover）在 Run 执行前由服务端适配，旧 maa-cli `tools/` 自管理运行时语义不再存在。

## 文件、参考数据与资产

- `adapters/files.ReferenceStore` 按 `LA_PLUMA_DATA_DIR`（含 `reference/`）与资源目录（`resource/` 与其根）的顺序读取 `materials.json`、`material-formulas.json`、`operator-materials.json`、`penguin-drop-data.json`、`StageActivityV2.json`；资源读取同时使用 `item_index.json`、`item_table.json`、`stages.json`、`battle_data.json` 与服务端资源覆盖顺序。缺失不报错到阻断服务，对应页面显示空/不可用；干员目录缺失/损坏时不返回内置伪目录，资源重载后 `AssetService` 目录缓存失效。
- Copilot 作业文件经 `POST /api/copilots/import` 写入受管目录（2 MiB 上限，解析非空 `stage_name`），导入文件与内部错误不回显敏感路径；取消、清空不会删除磁盘导入文件。
- 基建排班 JSON 位于 `MAA_CONFIG_DIR/infrast/`，路径解析用 `realpath` + 目录边界（`infrast` 根目录 realpath 也须位于 MAA 配置目录内），拒绝 `..`、非 `.json` 与符号链接逃逸；保存走临时文件原子替换，未知扩展字段保留。
- `LA_PLUMA_GAME_ASSET_DIR` 或资源 `template/` 提供 `/game-assets/item/*`、`/game-assets/avatar/*` 只读同源资产，声明 `Cross-Origin-Resource-Policy: same-origin`；物品图标按 `item_table.json`（回退 `item_index.json`）在 itemId/iconId 间双向解析别名，头像支持升变形态与 `_1`/`_2` 变体回退。

## PRTS 作业站

- `adapters/prts` 只向 PRTS 作业站发起只读 GET（`/copilot/query`、`/copilot/get/{id}`、`/set/get`、`/arknights/level`）；默认 `LA_PLUMA_PRTS_BASE_URL=https://prts.maa.plus`，单次尝试 15 秒超时，最多 2 次重试，重试基础退避 500ms 按指数增长（500ms、1s）。
- 仅网络错误、超时和 HTTP 408/429/502/503/504 重试，普通 4xx 不重试；调用 ctx 取消或截止时立即停止请求/退避，不重试。查询层对上游 `status_code` 非 200 的处理不触发传输层重试。
- 搜索 `orderBy=latest` 映射上游 `order_by=id`（`hot`/`views` 同名透传）；关卡目录缓存 30 分钟并在刷新失败时保留旧快照，过期后按 60 秒退避重试；Copilot 作业集进度由 Run 成功步骤写回 `copilot_progress`（按 profile + set + `itemIndex:copilotId:mode`），重置端点清空对应记录。

## 在线更新与限制

- 维护 Job 由 `usecase.MaintenanceService` 单飞（并发 409 `maintenance.update_in_progress`），阶段依次为 `queued|downloading|verifying|extracting|switching|reloading|succeeded|failed|canceled`；最近结果持久化在 `settings.maintenance.lastJob`，进程启动时遗留 `reloading` 若对应 active 指针已提交则记为 `succeeded`，否则标为 `failed`；旧数据 `restarting` 视为 `succeeded`，`canceled` 为终态，均不自动重试。`POST /api/maintenance/cancel` 是协作式取消：仅 `queued|downloading|verifying|extracting` 阶段真正取消 Job ctx，进入 `switching`（含不可逆版本目录发布）或 `reloading` 后的取消只记录不中断，以最终 `succeeded`/`failed` 为准；切换前取消保留旧 active 指针与运行目录并清理暂存目录，已发布后的重载失败仍按原有回滚。下载阶段通过可选 `progressPercent`（0–100）暴露可测量进度，阶段切换与终态清除，仅更新诊断态而不逐块落盘。
- `POST /api/maintenance/check-update` 只检查不下载：Core 按 `coreChannel` 解析版本清单，当前版本优先取运行中 Core 版本并回退 `core-active.json`；资源按 `resourceSource.source` 读取版本（`mirrorchyan` 带当前已安装版本查询 CDK 最新版本并刷新本地检查标记，`local` 读 `resource/version.json` 或 `version.json`，`git` 本地路径直接读、远端以带 ctx 的浅克隆读取临时目录）；两侧独立返回 `currentVersion`/`latestVersion`/`available`/`error`，单侧失败仍返回 200。手动检查始终立即执行，不受 `checkInterval` 限制。
- `adapters/maintenance` 从版本源/显式版本下载 Core 归档（按平台选择资产、可选 SHA-256、tar.gz/zip 安全检查）；资源源支持 `git`（固定系统 `git`，含本地路径/`file://`，配置不再保留 `backend`/libgit2，旧数据归一化移除该字段）、`local` 与 `mirrorchyan`（CDK 支持 `false`/明文/`{env}`/`{cmd}`，错误不回显凭据）。MirrorChyan `checkInterval` 以 `<LA_PLUMA_DATA_DIR>/resource-check.json` 原子持久化上次成功检查时间与快照版本，重启保留：自动资源更新在当前已安装版本快照距上次成功检查不足 `checkInterval` 秒时跳过（默认 600，0 禁用跳过）；手动检查/手动资源更新始终检查，更新或检查成功后刷新标记；查询携带当前版本，版本相同只刷新标记并直接成功、不下载（显式 SHA-256 校验仍下载校验）。资源发布目录含基础资源合并、结构校验与 Core 实际加载校验；资源更新以资源源优先，Core 更新以新 Core 自带资源优先并重建已激活的资源版本；版本目录与 `core-active.json`/`resource-active.json` 原子切换；失败保留旧指针。启动时若资源指针的 manifest 与当前 Core 不一致，则忽略该资源指针，回退到 Core 自带或配置的资源目录，待下一次资源任务重建。
- Core 更新后用 `lpn-server core verify` 子进程验证符号、版本与资源；验证通过后由维护 Job 在进程内卸载旧库（超过预算即判失败并标记 Core 不可用）并打开新 Core，成功直接 `succeeded`，失败回滚旧版本或保持 HTTP 在线并标记 Core 不可用，不退出 75。自动更新（`autoUpdate.enabled`）调度器每 6 小时在没有活动 Run/租约/维护 Job 时触发维护 Job：`updateCore=true` 时启动 Core Job（同时同步资源，与 `updateResource` 同开时只跑 Core，保持单飞），仅 `updateResource=true` 时启动资源 Job（MirrorChyan 按检查间隔新鲜度跳过）；失败写 `lastError` 不重试、不阻断启动。旧文档 `resourceSource.autoUpdate`/`warnOnUpdateFailure` 归一化迁移到 `autoUpdate.updateResource`/`warnOnFailure`，旧字段移除。`warnOnFailure=true` 时组件更新 Job 终态失败向已启用通知渠道发送通知（手动与自动统一文案，取消不发，同一 Job 去重，发送失败只记日志）。
- 首装/手动恢复使用 CLI：`lpn-server core install --version --sha256 --dir`、`lpn-server core verify --dir --resource`、`lpn-server resource install --dir [--source --url --branch --path --cdk --cdk-env --sha256 --force]`。`core install` 要求目标目录空或不存在、校验归档并验证加载；`resource install` 会合并现有基础资源并用 Core 验证，默认拒绝非空 `<dir>/resource`，需 `--force` 替换。

## 通知与预览上游

- `NotificationService` 渠道注册顺序固定 `feishu` → `telegram`，配置文档扩展字段原样往返；凭据只存服务端 `settings.notifications`，日志/诊断/错误体不回显。`POST /api/notifications/test` 使用渠道配置发测试消息；`Send` 广播读取 `settings.notifications`，仅顶层 `enabled=true` 且对应渠道 `enabled=true` 时构造渠道发送，单渠道初始化/发送失败或 panic 只记日志并继续其它渠道，不向调用方抛出。自动事件：Run 终态 `succeeded`/`failed`/`interrupted` 经 RunService 在终态持久化成功后异步发送（`stopped` 不通知，终态去重一次）；计划链从 `result.summary`（含 `planName`/`profiles[]`）生成链摘要；维护 Job 失败按 `autoUpdate.warnOnFailure` 发送；训练 `notifyOnComplete` 旧 Node 未消费，当前仅保存设置。
- 飞书渠道使用企业自建应用 SDK（需应用开启机器人能力并发布，授予 `im:message:send_as_bot`，目标群/用户可见），支持 text/interactive/image；Telegram 为 `botToken`/`chatId` 出站并做有限重试。
- 预览上游为可选 ScrcpyOverWebRTC 信令服务（默认回环 8443）；`adapters/preview.Gateway` 作为同源反向代理，隐藏管理面，只代理 `connect_client` Upgrade，签发一次性 15 秒票据并注入上游 token，丢弃 `Origin`/`Proxy-Authorization`，记录观看者用于上游状态；受管信令监听 `0.0.0.0` 供设备端 Agent 回连，启动前按目录实际布局选择静态资源（`assets/v1` 优先，否则 `assets/index.html` 所在 `assets`，都缺失返回 503）。签发前 Agent 未在线时按活动配置 ADB 执行预装 `agentd/run.sh`：该脚本是部署脚本会正常退出，ADB 等待/脚本执行/上线轮询使用分开的超时预算，脚本在可取消本机进程组中启动并在失败/超时清理本机进程组；随后确认上游 `/devices` 在线与设备端 `cloudphone-agent` 进程，成功后登记所有权，失败/超时/网关关闭时通过 ADB 清理已确认所有权的设备端 Agent 及辅助进程，外部已有 Agent 不登记也不清理；默认 `admin/admin123` 仍可签发实时票据，状态与启动日志会提示迁移。服务端快照按 profile ID 缓存与按需抓取，独立于信令，按 `preview` 设置间隔抓取 active profile 设备截图。
