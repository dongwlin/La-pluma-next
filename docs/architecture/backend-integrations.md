# 后端外部集成

本文件拥有 Go 服务端与 MaaCore、ADB、参考数据、PRTS、维护更新、通知及内置实时预览之间的边界、失败语义与兼容约束；不拥有 HTTP 字段、领域页面契约与实现细节。

## MaaCore 会话与执行

- `adapters/maacore` 通过 `packages/maa-go` 的 purego 绑定维护长期存活的 `Core`/`Session`：启动时打开一次并加载基础资源；首次连接 PlayCover 预设时向同一 Core 追加加载 iOS 平台差异资源（缺失会令连接失败）；执行前按 profile 连接参数确保 Session 连接；生产路径不包含 fake Core。
- Core 不可用（未安装、符号缺失、加载失败）返回不可用占位并记录 warning，不阻止控制面启动，但 `/readiness` 为未就绪。Core 回调经绑定事件泵复制；会话故障会标记 Core 毒化、设备回到未知并中断活动 Run，不自动重连设备或重试 Run；故障后可重建 native Session，但不自动连接设备或续跑。
- Run 的 Core 任务串行：一次只启动一个任务，成功以任务完成事件加 idle 屏障判定；重复、越级或非法事件不当作终态。`OfflineConfirm` 子任务按当前步骤 profile 的自动重连设置处理：关闭时复用停止流程让 Run 进入 `stopped`；开启（缺省）不额外停止或强制重连。
- 任务参数在 `usecase` 与 `domain/task` 归一化并校验；`POST /api/runs` 只接受 Core 任务类型，伪任务只经计划/任务流编译器展开。资源消耗需 admin 与显式资源消耗许可并写审计日志（静态编译步骤与运行期动态展开的要求见[执行身份与生命周期](execution.md)与[日常流程与定时触发](../specs/domain/scheduling.md)）。
- 进度由 Core 事件流投影，未观测字段缺省而不是伪造 0；终态只由 Run 状态机判定；投影与字段细节归实现。结构化日志写入有界内存与按 Run JSONL，保留策略由代码维护；大结果外置不改变终态（存储边界见[服务端运行时与持久化](backend-runtime.md)）。

## 设备与 ADB

- `adapters/adb` 执行 ADB 探活、截图与设备/本地端口发现，不持有 Run、设备占用或任务状态；ADB 路径可来自 profile 连接或默认值，解析为绝对路径，找不到或不可执行返回明确错误。PlayCover 预设忽略 ADB 路径且不要求本机 ADB。
- `adapters/emulator` 管理 Waydroid/PlayCover 外部运行时：按 profile 的连接预设与运行时启动时机决定对账时是否按需拉起；手动启动时机只探测不拉起；Run 执行连接前仍按需准备运行时，已就绪时复用；CloseDown 步骤结束后按运行时停止时机决定是否停止 Waydroid 会话或退出 PlayCover 游戏 App，默认不停止；运行时停止策略不受启动时机影响。非对应平台或运行时启动失败返回执行失败。
- 设备状态只有 `unknown` 与 `idle`：启动、Core 会话故障或未对账为未知；后台自动对账重试，手动对账/连接接口也能置为已对账；对账成功前 readiness 503 且调度触发关闭；执行前按 profile 确保 Core 连接，不要求先手动对账。
- 设备执行权按解析后的连接地址派生 `deviceKey` 分片（预设使用稳定 key）；同一设备忙返回冲突且不消耗幂等键；不同 deviceKey 因单 Core 串行排队。设备发现只返回候选项，不启动运行时、不改设备状态。
- 截图与设备预览只读设备状态与截图，不占用设备执行权；设备未授权或离线返回明确错误，截图失败不影响 Run 终态；PlayCover 预设的 ADB 截图/预览返回不可用。预览边界与契约详见[设备预览](../specs/domain/device-preview.md)。

## 文件、参考数据与资产

- 参考数据（`operator-materials.json`、`material-formulas.json`、`materials.json`、`penguin-drop-data.json`）不再从数据目录、`reference/` 或资源目录读取；服务端将上游分为 GameData 与企鹅物流两组，首次读取时按需拉取原始 JSON、在内存转换并原子写入 `<LA_PLUMA_DATA_DIR>/cache/reference/`。缓存按有效期复用，同组并发读取合并为单次拉取；拉取失败在退避期内返回旧缓存（无缓存时诚实返回未找到），转换结果为空或校验失败时绝不覆盖已有缓存，上游不可用时不阻断服务启动、不伪造内置数据。上游基址可经 `LA_PLUMA_GAMEDATA_BASE_URL` 与 `LA_PLUMA_PENGUIN_BASE_URL` 覆盖；参考数据状态经维护诊断暴露，管理员可经刷新接口强制刷新两组，单侧失败保留另一侧成功结果且并发刷新复用同一次请求，字段与状态定义以 OpenAPI 为准。干员目录（`item_index.json`/`item_table.json`）与关卡目录（`stages.json`）仍按数据目录与资源目录只读读取，资源重载后更新缓存。
- 活动表 `StageActivityV2.json` 本地文件优先作为覆盖；否则从配置的活动表 URL 在线拉取并缓存到数据目录，缓存按有效期复用并支持条件刷新；刷新失败时保留旧缓存或返回过期/不可用，不伪造活动。详见[统计与识别](../specs/domain/statistics.md)与[配置与跨平台支持](../guides/configuration.md)。
- Copilot 作业导入写入服务端受管目录并限制大小与字段；源路径、内部错误不回显，取消或清空不删除磁盘导入文件；作业集进度由成功步骤写回（语义见[作业](../specs/domain/combat.md)）。
- 基建排班 JSON 位于 MAA 配置目录的 `infrast/` 下：路径解析使用 realpath 与目录边界，拒绝 `..`、非 `.json` 与符号链接逃逸；保存走临时文件原子替换，未知扩展字段保留。
- 游戏资产通过同源 `/game-assets` 提供只读图标/头像，按资源元数据解析别名；旧来源缺失时按兼容回退，具体映射以代码为准。

## PRTS 作业站

- `adapters/prts` 只向 PRTS 作业站发起只读 GET，支持部署覆盖基础地址；单次请求有超时与有限重试，仅网络错误、超时与可重试 HTTP 状态重试，普通 4xx 不重试；调用取消或截止时立即停止请求与退避。
- 搜索排序映射、关卡目录缓存与短时旧快照回退、作业集展开等由服务层缓存并返回；上游不可用返回明确错误，不伪造结果。字段级契约见 [HTTP API 与 OpenAPI](../api/http.md)。

## 在线更新与维护

- 维护任务由 `usecase.MaintenanceService` 单飞：并发启动返回冲突；阶段从排队到终态，终态为成功/失败/取消；最近结果持久化在维护设置中，进程启动时根据已提交的 active 指针恢复未完成记录；取消是协作式，仅切换前阶段真正取消，切换及重载阶段只记录，不中断已发布版本的提交；失败保留旧 active 指针或进入 Core 不可用降级态，不退出进程，不自动重试。
- 检查更新只检查不下载：Core 与资源两侧独立返回当前/最新/是否可用/错误，单侧失败仍返回成功；资源源支持 Git（系统 `git`）、本地目录与 MirrorChyan（CDK 可为关闭/明文/环境变量/命令，错误不回显凭据）；MirrorChyan 的检查间隔新鲜度跳过自动检查但手动检查/更新不受限制，版本相同只刷新标记不下载。
- Core/资源更新成功后进程内重载并验证；失败回滚旧版本或保留 HTTP 在线并标记 Core 不可用。自动更新按配置间隔检查，无活动 Run 与维护任务时才触发，到点遇忙则跳过本次；Core 更新同时同步资源；失败写配置错误，不阻断启动。失败通知由 `autoUpdate.warnOnFailure` 控制，手动与自动统一文案，取消不发，同一任务只通知一次，发送失败只记日志。
- 首装与手动恢复使用服务端 CLI（`lpn-server core install/verify`、`resource install`），参数与部署细节见[部署指南](../guides/deployment.md)；维护接口语义见 [HTTP API 与 OpenAPI](../api/http.md)。

## 通知

- `NotificationService` 渠道注册顺序固定为 `feishu` → `telegram` → `webhook` → `bark`；配置扩展字段原样往返；凭据只存服务端设置文档，日志、诊断与错误体不回显；单渠道初始化/发送失败或 panic 只记日志并继续其它渠道，不向调用方抛出。
- 自动事件：Run 终态在终态持久化成功后异步通知已启用的出站渠道（成功/失败/中断发送，用户停止不发送，终态按 Run ID 去重一次）；计划链从结果摘要生成链摘要；维护任务失败按配置发送；训练完成在队列首位材料数据存在且材料满足目标（不因龙门币缺口阻塞）、队列推进与任务流保存持久化成功后异步发送，受养成 `notifyOnComplete` 开关控制，同一目标按持久化去重键去重（队列清空或首位目标变化时失效）。顶层与渠道开关同时启用才发送，发送失败不回滚业务终态。

## 内置实时预览

- 实时预览由 `adapters/preview.Gateway` 内置实现：使用纯 Go Pion WebRTC 作为媒体/信令端，二进制内嵌固定版本官方 scrcpy-server 与 Apache-2.0 许可证，不依赖外部信令服务、Agent 或上游账号密码；旧外部预览环境变量被忽略并在启动日志提示清理。
- 会话使用同源 `POST /api/device/preview/sessions` 与幂等 `DELETE /api/device/preview/sessions/{sessionId}`；服务端按 profile 的 ADB 配置验证授权/在线、必要时推送内置 scrcpy-server、经 adb reverse 优先并回退 forward 启动与管理设备端进程，关闭时清理 socket、进程组与隧道；协议帧解析、帧队列有界、关键帧请求、输入编码与超时/并发回收细节归代码；失败以 `preview.*` problem+json 返回，不阻止 HTTP 启动，快照模式保持可用。
- 快照缓存按 active profile 与请求 profile 隔离，缓存与信令独立；缺失时在设备已对账下按需抓取并合并同 profile 并发；未对账或无可用 profile 返回 `preview.snapshot_unavailable`；不同 profile 不复用画面。Host/IP 候选与端口可由部署环境变量约束。
