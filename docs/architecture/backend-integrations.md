# 外部集成

本文件维护 MAA CLI 子进程、资源目录解析、执行租约与动态任务、MAA profile、ADB 设备操作、日志文件与检查点、活动缓存、回调结果服务，以及 Telegram 通知渠道。

## MAA CLI 子进程与实时日志

`MAA_CLI_PATH` 在模块导入时解析一次：Docker 缺省 `/usr/local/bin/maa`，本地缺省 `maa`。

- 资源热更新经 `maa hot-update` 原生执行；Git 用官方 HTTPS 仓库，MirrorChyan 用独立镜像配置。`maa install`/`maa update` 本身已同步资源。
- 资源状态探测与版本、更新结果共用候选目录解析：按 `cli.toml` 的资源源定位生效基础资源——Git 读 `maa dir hot-update` 的 checkout，MirrorChyan 读数据目录 `MirrorChyan/MaaResource` 下 `current.json` 指向的代号快照（非法指针回退旧布局根）；连同 MaaCore 附带资源（`maa dir resource`）按 `last_updated` 取最新，与 Core 加载顺序一致。热更新补丁覆盖层只含 tasks 补丁、无版本信息，不进入候选。目录查找失败不静默降级；资源源配置不可读时同时探测两种来源。
- 资源消费者（干员目录、养成材料表、图标与头像、作业关卡目录与预设编队）共用同一候选目录清单与按文件解析：自后向前取第一个存在该文件的资源层，与 Core“后加载覆盖同名”一致；显式 `MAA_RESOURCE_DIR` 独占生效并跳过 CLI 解析。候选清缓存于资源同步或 Core 更新成功时失效；CLI 解析失败不缓存失败，当次回退到进程内可解析的基础资源根。物品索引/物品表缓存按 mtime/size 签名复用。
- Git 同步前读取 maa-cli 实际配置，优先级 `cli.json`、`cli.yaml`、`cli.yml`、`cli.toml`；检查已有 checkout 的 `origin` 与 Git URL 重写规则。旧仓库地址、SSH 设置或会改变官方目标的规则会报错并保留现有资源；系统 Git 无法核验时暂停同步。容器首装、Core 定时更新与任务内 Git 自动更新也走同一检查。
- `maaProcessService` 是唯一持有可写子进程状态 `taskStatus` 与实时日志缓冲的模块。`getTaskStatus` 只回答“是否有受管子进程、任务名与停止请求”，不能当流程或 Run 终态。

命令形态：

- 带任务名且不等待完成：`spawn` 后台执行，非 Windows 加 `detached`，stdio `ignore/pipe/pipe`，立即返回“任务已在后台启动”。
- 带任务名且等待完成：同样 `spawn`，等 `close` 后 resolve/reject，失败错误带 stdout/stderr、退出码、信号与诊断。
- 无任务名：`execFile` 同步执行，缺省 15 秒超时并 SIGKILL；维护命令经 `managedTaskName` 登记进 `taskStatus`，停止与关闭按同一任务进程路径识别并终止，端口忽略 `timeout` 时在退出宽限内兜底 SIGKILL。
- `execFile` 超时在裁决后先等待底层子进程实际退出再交还超时错误，租约与任务状态释放不早于子进程终止。

日志采集：两种 spawn 共用 UTF-8 按行采集器，跨 chunk 重建字符与回调，保留行内空白与空行，关闭/错误时冲刷末尾无换行内容且只结算一次。stderr 按完整行的 `ERROR`/`WARN` 提升级别；单行超过 64 KB 时省略内容并写明确截断标记。实时条目脱敏后写入，携带执行上下文的 `runId`/`operationId`（归属来自执行上下文，请求返回后仍在运行的子进程继续携带同一标识）。条目带进程实例身份与单调递增序号组成的 `id`、数值 `sequence`；同一记录在轮询快照中保持身份，清空与淘汰不重置序号，重启生成新实例身份。`logs/recent` 保留数组响应与最近窗口语义，不提供游标、按 Run 回读或持久归档。内存上限 `LA_PLUMA_MAX_REALTIME_LOGS`（缺省 5000，非法值回落默认），单次返回行数上限 500。

后台执行的捕获输出只保留最后 256 KB，裁剪从有效 UTF-8 字符边界开始；stdout/stderr 逐行写实时日志；maa-cli 结束时的 `Summary` 报告块在采集器中合并成一条实时日志，结束时不重复写整段聚合输出。stderr 匹配稳定诊断码并写日志：未知掉落、企鹅物流/一图流汇报失败、ADB 连接失败、账号切换失败、游戏启动失败。

`stopCurrentTask` 先按进程组发 SIGTERM（非 Windows；ESRCH 回落子进程信号），缺省 3000ms 未退出升级 SIGKILL；重复停止只返回等待中，不重复发信号。只有 `stopRequested` 置位的退出算 `stopped`；外部信号（OOM、SIGSEGV、被其他进程 kill）属于失败，保留退出码与信号。生命周期回调 `onBeforeStart`/`onStarted`/`onSettled` 可注入；`onSettled` 只在子进程真实退出或启动失败时运行，后台 HTTP 返回不触发。

Core/CLI/资源更新作为 Run 执行：Core 与资源更新经 `execMaaCommand` 的 `managedTaskName` 登记；CLI 更新（`maa self update` 或 `brew`/`winget`）经 `runCliUpdater` 以带任务名的 spawn 同步执行。三种更新的停止与关闭都走 `stopCurrentTask` 同一路径。

## 执行租约与动态任务

- `maaExecutionService` 维护固定的设备变更命令集合，`requiresMaaExecutionLease` 据此决定是否先取执行租约。
- `execMaaCommand` 取得租约后先跑 `onBeforeStart` 再 spawn；后台执行的租约在子进程实际退出（`onSettled`）后释放，“已启动”响应不等于完成也不释放租约。非设备变更命令直接进子进程模块，不申请租约。
- 动态任务 `execDynamicTask` 在 MAA 配置目录 `tasks/` 下为每次执行创建独立临时目录后以 `run` 执行：目录名由固定前缀、净化为字母数字的任务名与随机 nonce 组成，内含 `task.toml` 与记录 PID/开始时间的 `owner.json`；顶层 `client_type` 依次取运行时显式覆盖、任务 `params.client_type` 与连接 profile，供 maa-cli 加载对应服务区资源并设置 Core 客户端类型；`StartUp`/`Fight`/`CloseDown` 的 variant 若声明了与顶层不同的 `client_type`，或任务未声明顶层而只在 variant 里声明，写文件前返回 400，避免 maa-cli 用顶层值静默覆盖；`[[tasks]]` 与 `[tasks.params]` 由配置对象生成，字符串数组参数尝试 JSON 解析；命令行固定追加 `--batch`，任务文件输入参数按默认值处理，不等待交互。
- 动态任务目录与租约在失败和完成时都清理释放；启动时 `cleanupStaleDynamicTaskDirectories` 只删除“持有 PID 不存活且 `owner.json` 超过 24 小时”的固定前缀目录，缺失/损坏的归属标记、存活 PID、未过期目录与其他目录保留；`MAA_EXECUTION_BUSY` 与 `stopped` 原样抛出，其余错误重建字段后抛出。
- `getMaaVersion` 执行 `maa version` 并解析 `maa-cli` 与 `MaaCore` 版本行。

## profile 与连接

- MAA 配置目录由 `maa dir config` 解析并按进程缓存；并发共享同一次查询，失败在 30 秒冷却内复用同一错误，避免 CLI 故障期间反复 spawn。
- profile 名必须匹配 `[A-Za-z0-9][A-Za-z0-9_-]{0,63}`；配置路径 `resolve` 后校验未越出 `profiles/`，拒绝路径穿越。
- 读取 profile 返回 `{connection, instance_options}`：`connection` 并入 `[behavior]` 的 `auto_reconnect`，旧版误写在 `[connection]` 的值只在 `[behavior]` 缺失时兼容；`preset`/`touch_mode` 别名与大小写归一为 maa-cli 规范名（`PlayTools`→`PlayCover`、`maatouch`→`MaaTouch`）。文件不存在或读取失败返回环境默认连接与空实例选项。
- 保存走 `updateTextFile` 的读改写排队与文本原子替换；同一 profile 串行，解析或写入失败不写回。`connection` 与 `instance_options` 各自合并，`auto_reconnect` 写 `[behavior]`，旧 `[connection].auto_reconnect` 保存时迁移，其余未知字段原样保留。写入前校验 `preset`/`touch_mode`，非法值 400 `AGENT_CONFIG_PROFILE_INVALID` 且不落盘。
- `resourceSourceService` 读写 `cli.toml` 的 `[resource]` 与 `[resource.source]`，保存时把旧 `backend` 与 `[resource.remote]` 转为现行布局，保留其他 section、非活动来源与未知键；已有的非官方 URL 或 SSH 设置仍需人工纠正。`cliConfigService` 统一协调更新渠道与资源源的读改写，按路径排队并原子替换。
- `connectionService.resolveConnection` 是执行、预览、定时与维护入口共用的连接解析：profile 值按 `snake_case` 优先、`camelCase` 兼容，只有非空字符串生效，其余回落默认值；profile 名不合法 400 `AGENT_VALIDATION_PROFILE_ID_INVALID`。`resolveConnectionInput` 只在调用方声明 `allowOverrides` 时应用请求级显式覆盖，空白或缺失的覆盖值保留 profile 值。

## ADB 设备操作

`maaDeviceService` 只读设备事实，不持有任务状态、租约或 Run 终态。

- ADB 路径与地址在进入子进程前统一校验：路径拒绝 shell 元字符（Windows 绝对路径单独放行），地址限 `host:port` 或 `emulator-<serial>`。
- `discoverAdbDevices` 合并三类来源：当前 ADB 的 `adb devices -l`；Windows 上运行中模拟器进程旁的内置 ADB（按进程名匹配 BlueStacks、LDPlayer、夜神、MuMu、逍遥，在进程目录及上级检查内置 adb）；五个常见本机端口的 TCP 探测候选（状态 `candidate`，不自动连接）。
- 设备按地址合并，同名 serial 优先采用当前配置 ADB 的结果。
- `testAdbConnection` 依次检查 `adb version` 与设备列表状态：`device` 成功，`unauthorized`/`offline` 返回对应提示；否则尝试 `connect`，等待 1 秒后复查。
- `getGameClientState` 用 `dumpsys window` 解析前台包名（优先 `mCurrentFocus`，回落 `mFocusedApp`），与客户端类型期望包名比对。
- `captureScreen` 三步执行并按步骤设超时与 SIGKILL：检查设备 3s、按需连接 5s、`exec-out screencap -p` 读取屏幕 8s；超时错误标注失败步骤，图像以 base64 与采集时间返回。

## 日志文件边界与检查点

- MAA 日志目录由 `maa dir log` 解析并按进程缓存，失败有 30 秒冷却。文件列表递归收集 `.log` 并按修改时间倒序。
- `readLogFile` 先对日志目录与请求路径取 `realpath`，再按目录边界与扩展名检查：只允许目录内 `.log`，目录外符号链接与悬空目标拒绝。
- 内容从尾部按 64 KB 分块读取，单次最多 2 MB；窗口起始于行中间时丢弃首行残片。`totalLines` 按 split 语义分块统计，行数上限 5000。
- `cleanupLogs` 按修改时间从新到旧累加，删除超出保留上限的文件；上限 1–1024 MB。
- `createMaaLogCheckpoint` 在执行前记录 `asst.log` 的路径、字节数、文件身份（`dev/ino`）与边界前最多 256 字节的 SHA-256。`readMaaLogIncrement` 在文件身份与内容边界可验证时读取检查点之后的新增字节。
- MaaCore 把 `asst.log` 改名为 `asst.bak.log` 后，增量读取先核对备份文件身份；检查点偏移大于零时还要求边界摘要匹配。通过后按序读取备份从检查点到末尾、再读新 `asst.log` 从头开始；两段共用 `maxBytes`（默认最后 2 MiB）。备份缺失或核验失败返回空文本。
- `ok` 表示完整读取新增字节；文件原地变小、超出上限或短读返回 `truncated`；文件被替换或原地重写返回 `rotated`，从备份恢复的两段内容均在上限内完整读取时也保留该状态；检查点缺失或读取失败返回 `unreadable`。轮转或截断后仍可采信实际读到的回调；依赖完整日志判断回调缺失或计算整次统计时只接受 `ok`，也可用完整 CLI 摘要或任务内累计回调补充可确认字段。
- 调试截图列表从 MAA 状态目录 `debug/` 读取图片，响应只暴露文件名，不返回绝对路径。

## 活动查询与本地缓存

- `maaActivityService` 产出带状态快照：`active`/`none` 是来源肯定的答案，`stale` 是全部来源失败但保留上次成功数据，`unavailable` 是既无确认结果也无旧数据。
- 读取顺序：内存缓存 → 持久化 `activity-cache` → 短负缓存 → `maa activity` → 备用数据源；同一 `clientType` 的并发调用共享同一次在途查询。正缓存 TTL 10 分钟、负缓存 60 秒。
- 解析不出活动代号的结果只进短负缓存，不写正缓存，避免每次轮询重复启动 CLI。
- CLI 空输出不能单独证明“没有活动”：还需 MAA 活动表 `StageActivityV2.json` 存在且在 24 小时内与远端确认过（确认时间取 ETag 旁注文件 mtime 与内容 mtime 的较大者）。
- 活动缓存经 `activity-cache` 受控类型持久化，读改写合并其他服务区条目；保存失败只告警，不否决本次读取。
- 资源收集全开放窗口从活动表 `resourceCollection` 解析（服务区当地时刻减 `TimeZone` 得 UTC）；成功结果（含“表里没有窗口”）缓存 60 秒，读取失败只退避 5 秒，窗口不可读时按周表判定关卡开放。
- `replaceActivityCode` 把 `hd-数字` 改成当前活动代号；取不到时保持原值。
- `maaTaskCacheService.prepareMaaTaskCache` 在执行本地资源命令前，把共享缓存中的热更新文件快照进 `mkdtemp` 临时目录并写私有 ETag 旁注，使 maa-cli 强制的启动更新保持本地而不标记真实缓存为已远端确认；`MAA_CACHE_DIR` 优先于 `maa dir cache`。该缓存由 `execMaaCommandUnlocked` 挂接：后台任务在子进程退出后清理，其余命令返回前清理。

## 回调解析与结果服务

- `parseMaaCallbackEvents` 只保留 `Assistant::append_callback | ` 标记行中 `taskchain` 与目标值一致的 JSON 对象载荷；断行、非法 JSON、非对象与其他 taskchain 跳过，因此增量日志从半行开始也不产生错误事件。
- `details`、`what`、`class`、子任务名与字符串列表逐字段收窄；缺字段或类型不符按“未观察到”，不中断解析。
- 六个结果服务只描述单次步骤结论（`success`/`failed`/`skipped`），不能当整个 Run 终态；三者不可混同。
- award 不依赖结构化回调：按日志 `"first":["<BeginTask>"]` 分段和段内 `"task"` 事件判断六个领取项；未启用任何项返回单项 `skipped`，分段缺失回退“流程已完成”。
- recruit 解析 `Recruit` taskchain：统计开始/收取/加急/刷新次数与最高星级，`TaskChainError` 为 `failed`，标签或许可不足为 `skipped`；无事件回退“流程已完成”。`force_refresh` 与 `level3_recruitment_permit_reserve` 由 Core 消费，结果解析不重算。
- infrast 解析 `Infrast` taskchain：按 `class` 映射十一类设施（含回收站与副手换人），识别收产物、换班、无人机、线索收送与交流、专精训练；未选择设施返回 `skipped`。
- mall 解析 `Mall` taskchain：好友访问、信用购物、信用作战三项严格 `false` 才整体跳过；购买计数只统计 `exec_times` 缺失或为 1 的 `CreditShop-Bought`。
- fight 基于任务总结、命令输出与错误文本：理智耗尽、关卡未开放、剿灭奖励已领完归 `skipped`，其余错误 `failed`；理智判定同时检查输出短语与 Summary 段。
- 游戏任务解析 `OperProgress` 与 `SwitchTheme`：培养按 `OperProgressDetail`/`OperProgressSummary` 汇总成功、失败与跳过，并按配置计划反推没有回调的未执行专精目标为 `deferredMastery`（Core 每轮最多启动一项专精，训练室占用只发一条跳过回调，后续目标不再发）；主题按 `SwitchThemeByName*` 与 `SwitchThemeNotFound`/`SwitchThemeSkipped` 判定；缺有效回调时 `observed:false`。
- 肉鸽/生息演算的 `run_task` 先取租约、再创建日志检查点，并在释放租约前读取新增日志构建摘要：`Roguelike` taskchain 的结算、投资、事件、战斗结束、通宝替换与黑流策略回调保留结构，`TaskChainCompleted`/`TaskChainError`/`TaskChainStopped` 决定 `success`/`failed`/`stopped`，未观察到终态为 `incomplete`。`Reclamation` 无专用回调，只表达任务链终态与主题。`command=run` 且单个 `taskConfig.type` 为 `Roguelike`/`Reclamation` 的动态任务按同规则建检查点，`command` 按类型映射，`theme` 取 `params.theme`；批量 `taskConfigs` 不建检查点。摘要成功挂 `run.result.summary`，失败挂 `run.error.details.summary`。同步执行返回前采集，后台执行在退出回调中采集；被占用拒绝或未真正启动的执行不建采集、不产摘要；检查点创建或读取失败只跳过摘要，不影响执行。
- 肉鸽启动时同时注册进度跟踪器：运行中按 `asst.log` 增量维护 `mode`、局数、结算、最近 5 局、最近事件与目标局数，经 `run.progress.roguelike` 暴露；观察到 `BlackFlow*` 时带 `blackflow`（楼层、当前节点、行动力、最近路由与节点完成、里程碑、策略结果），普通集成战略与生息演算为 `null`。结束先收尾跟踪器再把最终快照并入 `summary.progress`，`summary.observed` 合并 `progress.observed`；同步、后台、停止、失败与关闭路径都释放跟踪器。

### 作业集逐项进度

作业集执行期间每 2 秒增量读 `asst.log`，把 `CopilotListLoadTaskFileSuccess` 的 `file_name` 映射回条目并推进逐项生命周期：第 k 份计划文件加载时，此前未结算条目结算为 `success`，该文件所属条目置 `running`。现有流程按计划文件路径映射，原生委托按文件名中的 copilot id 映射；两条路径共用观察、结算与汇总。

载荷按 JSON 解析，`details.file_name` 是 JSON 转义的路径（Windows 为 `C:\\...`），解码后比较；计划路径由 `path.join` 生成，分隔符、盘符与大小写可能不同，匹配前统一分隔符并在 Windows 忽略大小写。

推断依赖 MaaCore 的 `copilot_list` 执行顺序：`MultiCopilotTaskPlugin::_run` 在当前条目 `load` 成功后、跳转与战斗前发回调，一轮只处理一份文件；每轮末尾三星确认（`Copilot@WaitUntilEndOfAction`）失败会让 `PackageTask` 中止整条任务链，后续文件不再加载。因此下一份文件开始加载时上一轮全部完成检查已通过。观察只是执行中投影：组结束仍按退出码与最后加载文件重新结算；窗口缺失或路径无法匹配只会让更多条目留在未确认状态（失败记 `failed`，停止记 `stopped` 或 `pending`），不会把未确认条目算成功。

该前提随 MaaCore 版本变化。回放或假 CLI 只模拟事件顺序，不能证明真实回调时序；合入相关改动或升级 Core 后需在真实设备核对：多关连续时加载事件出现在上一关完成之后；中途失败后不再出现新加载事件；主动终止后已开始条目 `stopped`、未开始 `pending`；重复作业只在后续加载或组结束时统一结算一次。

### 原生 Copilot 委托

`executeCopilotEntries` 取得租约后先判定整组能否交给原生 `maa copilot`。原生命令按 uri 顺序生成一份 `copilot_list`：每条目一份计划文件、统一 `--raid`、多条目时强制编队、列表模式忽略 `loop_times`，没有 `user_additional`、`nav_name_override` 与逐条 `is_raid`。只有以下条件同时成立才委托：

| 条件 | 原因 |
| --- | --- |
| 条目数至少 2 | 单条目会改用 `filename` + `loop_times` 单文件模式，不下发 `stage_name`，也无法表达突袭 |
| 全部非预设编队 | 预设编队会关闭自动编队并写 `LaPlumaPresetBattleConfirm`，原生命令无对应入口 |
| `mode` 全组一致 | `--raid` 只有整组一个值，`both` 的 normal/raid 交替无法逐条表达 |
| 自动编队开启（`formationMode !== 'off'`） | 多条目时原生命令强制 `formation = true` |
| `loopTimes` 为 1 | 列表模式丢弃 `loop_times`，现有流程用重复计划文件表达循环 |
| 无 `user_additional` | 原生命令没有该参数 |
| 编队序号与助战参数为可表示整数 | 0 与缺省等价，非整数无法映射 |
| copilot id 不重复 | 原生缓存文件按 `<id>.json` 命名，重复 id 无法区分 |
| 每个条目 `displayStage` 等于本地 `Arknights-Tile-Pos` 中该关卡的 `code` | 原生命令用该代号作 `stage_name`；现有流程把它作为 `nav_name_override` 下发 |
| 本机 overlay 不改变用户已选参数 | 原生命令叠加 `<config>/overlays/copilot.<ext>` 任务默认值，用户未显式开启的布尔、为 0 的编号与空字符串可能被重新打开，命令行无法反向覆盖 |

overlay 优先级依 maa-cli 源码：预设按 `json`、`yaml`、`yml`、`toml` 取第一个存在的 overlay，再把用户布尔开关与默认值取或（`use_sanity_potion`、`add_trust`、`ignore_requirements`、`formation`），数字与字符串只在用户显式给出时覆盖；`maa run <task file>` 不读 overlay。委托资格读同一份生效 overlay：与用户选项冲突且 CLI 无法改回的值（关闭开关被设 true、用户为 0/空而 overlay 非 0/非空、未知参数）判 `overlay-conflict`；YAML 无法解析、overlay 不可读或损坏判 `overlay-unreadable`，两者都走现有动态执行路径。

回退条件：原生失败后，仅在增量日志 `ok`、未出现 `CopilotListLoadTaskFileSuccess` 且没有条目已结算成功时回退，避免重复消耗理智或重复结算；轮转恢复的回调可用于确认实际加载，但回退仍要求 `ok`。停止请求按停止结算。

原生命令把作业文件写在 maa-cli 共享缓存 `<cache>/copilot/<id>.json`，命中时不校验远端；现有流程每次重新获取。委托启动前删除本次条目的对应缓存文件（`invalidateCachedCopilotFiles`），保证原生路径与计划构建使用同一份内容；删除失败按原生失败处理并判断是否回退。

结果写在 `CopilotEntriesOutcome.delegation` 并透传到作业集 `summary.delegation`：`outcome` 为 `native-succeeded`/`native-failed`/`native-stopped` 或 `fallback-succeeded`/`fallback-failed`/`fallback-stopped`；`attempted` 恒为 true，`fallback` 表示发生过回退，`nativeError` 仅回退时出现。判断走向以 `outcome` 为准，旧客户端可忽略这些字段。

原生委托由 `LA_PLUMA_COPILOT_NATIVE_DELEGATION` 控制，默认关闭：未设置、空值、`0`/`false`/`off`/`no`/`disabled` 或无法识别的取值都走现有流程；只有 `1`/`true`/`on`/`yes`/`enable`/`enabled`（大小写不敏感，忽略首尾空白）才交给原生命令。开关只决定是否尝试，等价条件、回退判据、缓存失效与 `delegation` 字段不随开关变化。进程内首次判定时输出一次 `CopilotPlan` INFO 日志，`data` 带环境变量名与原始取值。回滚只需删除变量、置空或改关闭值并重启，不需要回退代码或清理数据。上线前需在真实 MAA Core 与设备上核对选段、跳过已完成、编队、进度与手动交接；灰度期间出现关卡/突袭不符、条目重复执行、编队或助战未生效、未通关显示成功、手动模式出现原生委托时先回滚再排查。

## 通知与 Telegram

- `createNotificationService` 持有配置、渠道注册表与出站端口；注册表当前只有 `telegram`，微信、钉钉、邮件、Bark 为预留。
- `sendNotification` 只发启用渠道；单渠道失败记入 `errors`，不阻断其他渠道；总开关关闭直接返回“通知功能未启用”。
- `shouldCaptureScreenshot` 在存在配置完备且支持图片的启用渠道时为 true。
- Telegram 文本用 `sendMessage` 加 Markdown；图片用 FormData/Blob 构造 multipart `sendPhoto`。图片超过 10MB 或三次重试（间隔 2s、4s）仍失败时回退纯文本。
- `botToken` 只存在于运行时配置，不进入发送结果 DTO 或日志；`getConfig` 返回完整配置且不与运行时共享引用。`testChannel` 支持仅本次测试的配置覆盖，不写回运行时。
- `buildTaskCompletionMessage` 按 actions/reports 的失败与跳过归一化通知级别与标题，组装执行结果、掉落汇报、任务总结、跳过与失败段落；游戏任务动作在汇总行下追加逐干员培养结果、原因与本轮未执行的专精目标。
- Telegram Bot 是独立命令通道，进程级默认实例绑定真实出站端口与 MAA 服务。同一实例同一时刻只有一个轮询会话：`init` 先同步停止旧会话再按新配置启动，旧会话在途请求被中止，迟到更新不再派发。
- 长轮询停留 30 秒、请求时限 40 秒，`getUpdates` 为 POST 且出站端口不自动重放；无更新间隔 2 秒、出错重试 5 秒；多实例 `Conflict: terminated by other getUpdates` 静默降级；offset 在派发时推进。
- 会话持有独立 AbortController：长轮询、轮询间隔、等待与命令内倒计时绑定同一 signal；`attachLifecycle` 把停止能力注册进关闭流程，同一 lifecycle 只注册一次。
- 授权优先 `allowedUserIds`，为空时按单 `chatId` 兼容比较 chat 或 user ID；缺整数 `update_id` 的更新忽略，非文本或缺 chat/from 的条目只推进 offset。
- 文本按“作业 URI → 关键词 → 带参关键词 → `/命令`”解析；startup、fight、copilot、roguelike 先停止当前任务再执行新任务；`/run` 直接调用 `executeScheduleNow`，不创建 HTTP Run 包装。
- 启动初始化读取持久化 `notification` 恢复通知服务，再以 `channels.telegram`（叠加当前 profile 的 ADB 路径与地址）启动 Bot；未启用不启动，生命周期接入失败则放弃本次启动。
