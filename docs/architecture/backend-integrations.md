# 后端外部集成

本文维护服务端与 MAA CLI、MaaCore、ADB、ScrcpyOverWebRTC 及 Telegram 之间的边界契约、失败语义与兼容规则；具体命令形态、常量与实现细节以代码为准。

## MAA CLI 子进程与实时日志

- `maaProcessService` 是唯一持有可写子进程状态与实时日志缓冲的模块。受管子进程按子进程对象登记并记录执行上下文里的 `runId`，因此不同设备的并发执行各自可停：按 `runId` 停止只作用于该 run 的登记，旧式停止只处理无 Run 的进程与当前 run。`getTaskStatus` 只回答“是否有受管子进程、任务名与停止请求”（并发时取最近登记的投影），不能当流程或 Run 终态；`getRunTaskStatus(runId)` 给出单个 run 的进程投影。
- 实时日志按 UTF-8 行采集；单行超过 64 KB 时省略内容并标记截断。条目携带执行上下文 `runId`/`operationId`、进程实例身份与递增 `sequence`；内存上限 `LA_PLUMA_MAX_REALTIME_LOGS`（默认 5000），单次返回最多 500 行。实时缓冲不提供游标、完整回读或持久归档；`GET /logs/recent` 可选 `runId`/`profileId` 过滤当前窗口，且缓冲按整进程共享、跨设备淘汰，不带条件时读到的仍是全局窗口。旧 `/tasks/status` 与 `/runs/current` 的 `logs` 字段只带最近 500 条窗口拷贝，不再序列化整份缓冲。
- 停止先按进程组 SIGTERM，未退出升级 SIGKILL；重复停止只返回等待中。按 `runId` 的停止使用 `stopRunTask`，旧式无 `runId` 停止对无主进程使用 `stopUnownedTasks`，关闭流程使用 `stopAllTasks`。只有该子进程的 `stopRequested` 置位的退出算 `stopped`，外部信号属于失败。`onSettled` 只在子进程真实退出或启动失败时运行。

### 资源目录与更新

- 资源热更新经 `maa hot-update` 原生执行；`maa install`/`maa update` 本身已同步资源。
- 资源状态探测与版本共用候选目录：按 `cli.toml` 的资源源定位生效基础资源（Git 读 hot-update checkout，MirrorChyan 读数据目录下 `current.json` 指向的快照），连同 MaaCore 附带资源按 `last_updated` 取最新，与 Core 加载顺序一致；热更新补丁覆盖层不含版本信息，不进入候选。
- 资源消费者（干员目录、养成材料表、图标头像、作业关卡目录）共用同一候选清单与按文件解析：自后向前取第一个存在该文件的资源层，与 Core“后加载覆盖同名”一致；显式 `MAA_RESOURCE_DIR` 独占生效并跳过 CLI 解析。候选缓存于资源同步或 Core 更新成功时失效。
- Git 同步前读取 maa-cli 实际配置，核对已有 checkout 的 `origin` 与 Git URL 重写规则；会改变官方目标的旧地址、SSH 设置或无法核验的系统 Git 时暂停同步并保留现有资源。容器首装、Core 定时更新与任务内 Git 自动更新共用该检查。

## 执行租约与动态任务

- `maaExecutionService` 维护固定的设备变更命令集合，`requiresMaaExecutionLease` 据此决定是否先取租约。取得租约后先跑 `onBeforeStart` 再 spawn；后台执行的租约在子进程实际退出后释放，“已启动”响应不等于完成。非设备变更命令不申请租约；动态多任务在最外层取一次租约并携带 `profileId`/`deviceKey`，内层步骤复用该租约而不是各自加锁。基础锁与设备锁双向校验：维护命令、无配置入口与任意设备执行互斥，不同设备之间可并发。租约的占用、回收与快照语义见[执行身份与生命周期](execution.md#52-外部占用)。
- 动态任务在 MAA 配置目录 `tasks/` 下为每次执行创建独立临时目录，内含 `task.toml` 与记录 PID/开始时间的 `owner.json`；顶层 `client_type` 依次取运行时显式覆盖、任务 `params.client_type` 与连接 profile。执行配置存在时，`run` 与设备动作命令追加 `--profile <uuid>`；未携带配置的调用在命令执行前解析当前活动配置，没有活动配置时不追加参数。
- 设备执行按 profile 解析出的连接地址派生 `deviceKey`：租约按设备分片，子进程环境覆盖 `MAA_STATE_DIR=<data>/maa-state/<deviceKey>`，因此 `asst.log`、`asst.bak.log` 与 `debug/` 截图按设备隔离；同一设备上的不同配置共享同一状态目录并继续串行。日志检查点创建时绑定发起执行的 `profileId`，同一进程内并发执行不会把其它设备的日志读成本次结果。
- 动态任务目录与租约在失败和完成时都清理；启动时只删除“持有 PID 不存活且 `owner.json` 超过 24 小时”的固定前缀目录，缺失或损坏的归属标记保留。`MAA_EXECUTION_BUSY` 与 `stopped` 原样抛出，其余错误重建字段后抛出。

## profile 与连接

- 执行配置的 `profile.id` 是 UUID v4，同时是 maa-cli profile 名、`data/profiles/<uuid>/` 数据目录与 Run 元数据。创建配置时把 `profiles/default.toml` 的 `connection` 与 `instance_options` 复制到 `profiles/<uuid>.toml`；非 UUID 的既有 maa profile 只能经导入接口显式导入，不自动全量迁移。
- MAA 配置目录由 `maa dir config` 解析并按进程缓存，失败在冷却期内复用同一错误；profile 名必须匹配 `[A-Za-z0-9][A-Za-z0-9_-]{0,63}`，配置路径 `resolve` 后校验未越出 `profiles/`。
- 读取 profile 返回 `{connection, instance_options}`：`connection` 并入 `[behavior].auto_reconnect`，旧版误写在 `[connection]` 的值只在 `[behavior]` 缺失时兼容；`preset`/`touch_mode` 归一为 maa-cli 规范名。文件缺失或读取失败返回环境默认连接与空实例选项。
- 保存走文本文件读改写排队与原子替换；同一 profile 串行，解析或写入失败不写回。`connection` 与 `instance_options` 各自合并，未知字段原样保留；非法 `preset`/`touch_mode` 返回 400 且不落盘。
- `connectionService.resolveConnection` 是执行、预览、定时与维护入口共用的连接解析：必须传入显式配置 id；只有“当前配置”语义的入口使用 `resolveActiveConnection` / `resolveConnectionOrActive`，没有活动配置时直接报错而不是回退固定 profile。profile 值按 `snake_case` 优先、`camelCase` 兼容，只有非空字符串生效。请求级显式覆盖只在调用方声明 `allowOverrides` 时应用；空白或缺失值保留 profile 值。

## ADB 设备操作

`maaDeviceService` 只读设备事实，不持有任务状态、租约或 Run 终态。

- ADB 路径与地址在进入子进程前校验：路径拒绝 shell 元字符（Windows 绝对路径单独放行），地址限 `host:port` 或 `emulator-<serial>`。
- 设备发现合并当前 ADB、Windows 模拟器内置 ADB 与常见本机端口候选；设备按地址合并，同名 serial 优先当前配置 ADB。连接测试依次检查 `adb version` 与设备列表状态，`unauthorized`/`offline` 返回对应提示，否则尝试 `connect` 并复查。
- 前台包名优先 `mCurrentFocus`、回落 `mFocusedApp`，与客户端类型期望包名比对。截图按检查设备、按需连接、`exec-out screencap -p` 三步执行并分别设超时；超时错误标注失败步骤。

## 日志文件边界与检查点

- 日志目录按执行配置的设备解析：设备执行写入 `data/maa-state/<deviceKey>/debug/`，列表、读取、清理、截图与仓库/干员识别解析默认使用当前活动配置的目录；没有活动配置时回落到 `maa dir log` 的进程级目录。识别端点显式传入 `profileId` 时读该配置设备目录下的 `asst.log`，与执行子进程写入位置一致。文件列表递归收集 `.log` 并按修改时间倒序。
- `readLogFile` 先对日志目录与请求路径取 `realpath`，只允许目录内 `.log`；目录外符号链接与悬空目标拒绝。内容从尾部按 64 KB 分块读取，单次最多 2 MB；窗口起始于行中间时丢弃首行残片，行数上限 5000。
- `cleanupLogs` 按修改时间从新到旧累加，删除超出保留上限的文件；上限 1–1024 MB。
- 检查点记录 `asst.log` 的路径、字节数、文件身份（`dev/ino`）与边界前最多 256 字节的 SHA-256。增量读取要求文件身份与内容边界可验证；MaaCore 轮转出 `asst.bak.log` 时先核对备份身份，再按序读备份与新的 `asst.log`。
- 读取状态：`ok` 完整读取新增字节；文件原地变小、超出上限或短读为 `truncated`；文件被替换或原地重写为 `rotated`；检查点缺失或读取失败为 `unreadable`。依赖完整日志判断回调缺失或计算整次统计时只接受 `ok`，也可用完整 CLI 摘要或任务内累计回调补充可确认字段。
- 调试截图列表从 MAA 状态目录 `debug/` 读取图片，响应只暴露文件名，不返回绝对路径。

## 活动查询与本地缓存

- `maaActivityService` 产出带状态快照：`active`/`none` 是来源肯定的答案，`stale` 是全部来源失败但保留上次成功数据，`unavailable` 是既无确认结果也无旧数据。
- 读取顺序：内存缓存 → 持久化 `activity-cache` → 短负缓存 → `maa activity` → 备用数据源；同一 `clientType` 的并发调用共享同一次在途查询。正缓存 10 分钟、负缓存 60 秒。解析不出活动代号的结果只进短负缓存，不写正缓存。
- CLI 空输出不能单独证明“没有活动”：还需活动表在 24 小时内与远端确认过。活动缓存经 `activity-cache` 受控类型持久化，读改写合并其他服务区条目；保存失败只告警，不否决本次读取。
- 资源收集全开放窗口从活动表 `resourceCollection` 解析；成功结果（含“表里没有窗口”）缓存 60 秒，读取失败只退避 5 秒，窗口不可读时按周表判定关卡开放。
- `replaceActivityCode` 把 `hd-数字` 改成当前活动代号；`maaTaskCacheService` 在执行本地资源命令前把热更新文件快照进临时目录并写私有 ETag 旁注，避免 maa-cli 启动更新把真实缓存标记为已远端确认。

## 回调解析与结果服务

- `parseMaaCallbackEvents` 只保留 `Assistant::append_callback | ` 标记行中 `taskchain` 与目标值一致的 JSON 对象载荷；断行、非法 JSON、非对象与其他 taskchain 跳过，因此增量日志从半行开始也不产生错误事件。`details`、`what`、`class`、子任务名与字符串列表逐字段收窄；缺字段或类型不符按“未观察到”，不中断解析。
- 六个结果服务只描述单次步骤结论（`success`/`failed`/`skipped`），不能当整个 Run 终态，三者不可混同。各结果的判定细节以对应 `*ResultService` 为准；回退文案与“已启动训练”等语义不在集成层重新定义。
- 肉鸽/生息演算的 `run_task` 先取租约、再创建日志检查点，并在释放租约前读取新增日志构建摘要：`TaskChainCompleted`/`TaskChainError`/`TaskChainStopped` 决定结论，未观察到终态为 `incomplete`。摘要成功挂 `run.result.summary`，失败挂 `run.error.details.summary`；检查点创建或读取失败只跳过摘要。
- 肉鸽启动时同时注册进度跟踪器，运行中按 `asst.log` 增量维护 `mode`、局数、结算、最近 5 局、最近事件与目标局数，经 `run.progress.roguelike` 暴露；观察到 `BlackFlow*` 时带 `blackflow` 子投影。结束先收尾跟踪器再把最终快照并入 `summary.progress`，同步、后台、停止、失败与关闭路径都释放跟踪器。

### 作业集逐项进度

- 作业集执行期间每 2 秒增量读 `asst.log`，把 `CopilotListLoadTaskFileSuccess` 的 `file_name` 映射回条目并推进生命周期：第 k 份计划文件加载时，此前未结算条目结算为 `success`，该文件所属条目置 `running`。
- 载荷按 JSON 解析，`details.file_name` 是 JSON 转义路径；计划路径由 `path.join` 生成，匹配前统一分隔符，Windows 忽略大小写。原生委托按文件名中的 copilot id 映射，两条路径共用观察、结算与汇总。
- 推断依赖 MaaCore 的 `copilot_list` 执行顺序：当前条目加载后才发回调，每轮末尾三星确认失败会中止整条任务链。该前提随 Core 版本变化；观察只是执行中投影，组结束仍按退出码与最后加载文件重新结算。回放或假 CLI 不能证明真实回调时序，升级 Core 后需在真实设备核对。

### 原生 Copilot 委托

`executeCopilotEntries` 取得租约后先判定整组能否交给原生 `maa copilot`。只有以下条件同时成立才委托：

| 条件 | 原因 |
| --- | --- |
| 条目数至少 2 | 单条目会改用 `filename` + `loop_times` 单文件模式，无法表达突袭 |
| 全部非预设编队 | 预设编队会关闭自动编队并写确认标记，原生命令无对应入口 |
| `mode` 全组一致 | `--raid` 只有整组一个值，`both` 的普通/突袭交替无法逐条表达 |
| 自动编队开启 | 多条目时原生命令强制 `formation = true` |
| `loopTimes` 为 1 | 列表模式丢弃 `loop_times` |
| 无 `user_additional` | 原生命令没有该参数 |
| 编队序号与助战参数为可表示整数 | 非整数无法映射 |
| copilot id 不重复 | 原生缓存文件按 `<id>.json` 命名 |
| 每个条目的 `displayStage` 等于本地 `Arknights-Tile-Pos` 的关卡 `code` | 原生命令用该代号作 `stage_name` |
| 本机 overlay 不改变用户已选参数 | 命令行无法反向覆盖 overlay 默认值 |

- overlay 冲突或不可读、原生失败后增量日志不是 `ok`、已出现加载事件或已有条目结算成功时，不走原生路径或回退到现有动态执行，避免重复消耗理智或重复结算。委托启动前删除本次条目的 `<cache>/copilot/<id>.json`，保证原生路径与计划构建使用同一份内容。
- 结果透传为 `summary.delegation`，`outcome` 区分 `native-*` 与 `fallback-*`。开关 `LA_PLUMA_COPILOT_NATIVE_DELEGATION` 默认关闭；只有显式启用值才尝试原生，等价条件、回退判据与字段不随开关变化。上线前需在真实 Core 与设备上核对选段、编队、进度与手动交接；出现关卡/突袭不符、重复执行或未通关显示成功时先回滚再排查。

## 通知与 Telegram

- `createNotificationService` 持有配置、渠道注册表与出站端口；当前只有 `telegram`，其余为预留。`sendNotification` 只发启用渠道，单渠道失败记入 `errors` 不阻断其他渠道；总开关关闭直接返回未启用。图片通知在存在配置完备且支持图片的启用渠道时截图；超过 10MB 或三次重试仍失败时回退纯文本。
- `botToken` 只存在于运行时配置，不进入发送结果 DTO 或日志；`getConfig` 返回完整配置且不与运行时共享引用；`testChannel` 的覆盖不写回运行时。`buildTaskCompletionMessage` 按 actions/reports 的失败与跳过归一化通知级别与标题，并附游戏任务逐干员结果与本轮未执行的专精目标。
- Telegram Bot 是进程级默认实例，同一实例同一时刻只有一个轮询会话；`init` 先停止旧会话再按新配置启动，迟到更新不再派发。长轮询、轮询间隔、等待与命令内倒计时绑定同一 AbortController，关闭时中止。
- 授权优先 `allowedUserIds`，为空时按单 `chatId` 兼容比较 chat 或 user ID；文本按“作业 URI → 关键词 → 带参关键词 → `/命令`”解析。startup、fight、copilot、roguelike 与 `/stop` 只停止没有 Run 身份的受管子进程（Bot 启动的任务）与未关联 Run 的流程，不终止其它设备或其它配置正在执行的 Run；`/run` 直接调用 `executeScheduleNow`，不创建 HTTP Run 包装。
- 启动初始化读取持久化 `notification` 恢复通知服务，再以 `channels.telegram`（叠加当前 profile 的 ADB 路径与地址）启动 Bot；未启用不启动，生命周期接入失败则放弃本次启动。
