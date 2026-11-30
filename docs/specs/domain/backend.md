# 服务端运行时与持久化

本文件维护服务端分层方向、请求管道、响应 envelope、启动/就绪/关闭流程与各类运行数据的持久化语义。

## 分层与依赖方向

```text
utils / config → services → controllers → routes → app.ts / server.ts
```

- `utils/`、`config/` 提供连接默认值、跨平台路径与响应、文件、日志工具；`services/` 持有 MAA/ADB 子进程、Run、调度、通知等业务逻辑；`controllers/` 承接请求解析、校验与 envelope 装配；`routes/` 只做端点映射与 router 装配；`app.ts`/`server.ts` 是仅有的两个顶层入口。`routes/agent.ts` 是 Agent API 聚合入口，只声明契约文档与领域 router 的挂载清单，不缓存运行状态、不直接发起副作用。
- 每层只允许导入同层或更低层，允许目标表在 `apps/server/scripts/guardrails.ts`；`scripts/` 可调用业务代码，业务代码不得依赖 `scripts`。
- `pnpm --filter la-pluma-next-server guardrails` 是服务端唯一的静态正确性门禁，也是 `verify` 的第一步：`layer-inversion`、`import-cycle`、`unlayered-file`、`explicit-any`、`suppression-directive`、`double-assertion` 任一命中即失败，不设存量例外。动态 `import()` 不参与环检查，静态环必须为零。

## 请求管道

`createLaPlumaApp(options)` 返回独立的 Express 应用，是唯一组装入口。中间件与挂载顺序：

1. 固定 `query parser` 为 `simple`：Express 5 的 `req.query` 是只读 getter，固定后查询参数保持单值扁平结构。
2. CORS：`origin:'*'`，只声明浏览器可跨域读取响应，不承担鉴权；预检在鉴权之前应答。服务不使用 Cookie，不支持浏览器凭据模式，跨域调用一律通过 token 头鉴权。`/game-assets` 不参与 CORS，并声明 `Cross-Origin-Resource-Policy: same-origin`。
3. 请求 id 中间件，注册在鉴权与请求体解析之前。
4. 信令票据签发入口，注册在 JSON parser 之前（登录不读业务请求体）。无令牌时只接受同源签发，设置 `LA_PLUMA_TOKEN` 后由令牌把关；Express 5 通配符必须命名（`*splat`），信令路径的其余请求与上游管理端点一律固定 JSON 404。
5. `/health` 与 `/readiness` 探针。
6. `/api` 命名空间：router 内先 `optionalApiAuth`；`/copilot-files` 使用独立 JSON 解析上限（按文件上限的最坏转义膨胀推导），其余用默认 `express.json()`，鉴权始终先于 JSON 解析。无令牌模式在鉴权后为 `/diagnostics` 增加每来源限流（默认每分钟 30 次，429 `AGENT_RATE_LIMITED`）；依次挂载本地作业文件上传、用户配置、Agent 聚合与干员台词路由后，未匹配路径返回 JSON 404 `AGENT_ROUTE_NOT_FOUND`，最后挂统一错误出口。
7. 生产静态资源：仅 `NODE_ENV=production` 挂载。`/api`、`/health`、`/readiness`、`/game-assets` 与信令路径先 `next('router')` 跳出；其余请求经 `express.static` 与 SPA fallback（无扩展名返回 `index.html`），挂载点随 `LA_PLUMA_BASE_PATH` 偏移。

请求 id：请求头 `x-request-id` 可选，合法值为 1–64 位字母、数字与 `.`、`_`、`:`、`-`，首字符必须是字母或数字。合法值原样沿用，同一值出现在响应头 `x-request-id`、响应 `meta.requestId` 与该请求日志；缺失、超长或含其他字符时丢弃客户端值并生成 UUID，不回显非法输入。中间件位于鉴权与解析之前，所以 401/400 等前置失败、响应 meta 与日志共用同一个 id。

认证与限流：设置 `LA_PLUMA_TOKEN` 后，信令票据入口与 `/api` 都需要令牌；未设置时认证关闭；`/health`、`/readiness` 与只读 `/game-assets` 不经过鉴权。令牌请求头、令牌比较、401/429 语义、认证失败与信令签发的限流阈值/窗口/来源判定由[部署指南](../../guides/deployment.md#跨域与访问来源)统一维护。实现上令牌两侧先 SHA-256 再 `timingSafeEqual`，401 带 `WWW-Authenticate`；限流键优先 `req.ip`，来源条目有上限，窗口、阈值与时钟可注入。

响应 envelope：

```json
{ "success": true, "message": "…", "data": {}, "meta": { "requestId": "…", "dryRun": false } }
```

```json
{ "success": false, "message": "…", "error": { "code": "…", "details": {}, "retryable": false }, "meta": { "requestId": "…", "dryRun": false } }
```

`meta` 固定含 `requestId` 与 `dryRun`；requestId 优先取中间件写入的 `req.id`，未经中间件的调用回退到同一套校验规则下的请求头。dry-run 复用成功 envelope，`data` 为 `{plan}` 且 `meta.dryRun:true`。业务错误用 `agentError(code, message, options)` 构造，公开字段固定为 `code`/`statusCode`/`details`/`retryable`；路由与控制器经 `asyncHandler` 交给统一出口 `apiErrorHandler`。

错误出口：已发送响应头则交回错误链；携带 400–599 状态的业务错误保留公开 `code`/`message`/`details`/`retryable`，状态越界按 500，`retryable` 只来自错误本身；未知内部错误统一 500，不泄露 message、details 或堆栈；4xx 记 WARN、5xx 记 ERROR，日志与响应不回显查询串。

入口层稳定错误码：

| code | HTTP | 触发 |
| --- | --- | --- |
| `AGENT_ROUTE_NOT_FOUND` | 404 | `/api` 下未匹配路径 |
| `AGENT_AUTH_REQUIRED` | 401 | 令牌模式开启且未携带有效令牌 |
| `AGENT_RATE_LIMITED` | 429 | 认证失败次数或匿名诊断请求超限 |
| `AGENT_REQUEST_BODY_INVALID` | 400 | 请求体不是有效 JSON |
| `AGENT_REQUEST_BODY_TOO_LARGE` | 413 | 请求体超过允许大小 |
| `AGENT_REQUEST_CHARSET_UNSUPPORTED` | 415 | 请求字符集不支持 |
| `AGENT_REQUEST_PATH_INVALID` | 400 | 路径参数无法解码 |
| `AGENT_INTERNAL_ERROR` | 500 | 未识别的内部错误 |
| `COPILOT_FILE_INVALID` | 400 | 本地作业文件请求体或内容不合法 |

### 本地作业文件导入

浏览器文件选择与粘贴 JSON 文件都经 `POST /api/copilot-files` 上传为受管作业文件，队列执行时按受管路径读取；该入口不进入 Agent manifest/OpenAPI。

- 请求体 `{name?: string, content: string}`。`content` 必须是字符串，UTF-8 字节数不超过 2 MiB，解析后是 JSON 对象（数组与标量不接受），且包含非空字符串 `stage_name`；其余字段不参与校验。
- `name` 只用于展示：非字符串或缺失回退 `copilot.json`；去掉路径成分、只保留安全字符并统一 `.json` 后缀；落盘文件名固定 `<uuid>.json`。
- 成功 `data` 为 `{path, name, bytes, stage, stageId}`；`path` 是受管目录内绝对路径；`stage` 按资源地图表解析，`stageId` 是文件原始标识，解析不到代号时 `stage` 回退 `stageId`。失败返回 400 `COPILOT_FILE_INVALID`，`details.reason` 标识校验项，不回显内容。
- JSON parser 上限取 `COPILOT_FILE_MAX_BYTES` 的 6 倍加 64 KiB 包装余量，恰好 2 MiB 的 `content` 可完整通过；超过返回 413。service 独立校验 UTF-8 字节数，超限返回 400（`reason: content_too_large`）。
- 文件写入 `resolveAppPaths().appDataDir/copilot-imports/`，目录按需创建，权限 `0o600`；错误与日志不记录内容。

## 探针

- `/health` 是存活探针，恒定返回 `{success:true, status:'ok'}`，容器存活检查使用它。
- `/readiness` 反映初始化、Run 存储与 draining：可就绪 200，否则 503；带 `Cache-Control: no-store`，`status`/`checks`/`reasons` 来自进程内快照，不探测 ADB/MAA 或外网，也不含路径、凭据与错误文本。初始化失败后保持不可就绪直到完成一次完整初始化；关闭开始（draining）后立即不可就绪。

## 启动、就绪与关闭

`createLaPlumaServer(options)` 同步解析端口与 HTTPS 配置（有效 HTTPS 选项用 `node:https`，否则 `node:http`），组装生命周期与就绪投影，返回尚未监听的句柄。端口 `PORT` 缺省 3000，取值 0–65535；应用路径按模块位置锚定，与 cwd 无关。HTTPS 由 `LA_PLUMA_HTTPS_CERT_PATH`/`LA_PLUMA_HTTPS_KEY_PATH` 同步校验并决定协议。

生命周期步骤按固定顺序注册，关闭时逆序释放：

| 注册顺序 | 步骤 | start | close |
| --- | --- | --- | --- |
| 1 | `webrtc-preview` | 无 | 释放预览资源 |
| 2 | `agent-run-store` | 恢复 Run 存储 | 无 |
| 3 | `http-transport` | 挂载信令网关并监听 | 关闭网关并排空 HTTP |
| 4 | `execution-shutdown` | 无 | 执行收尾 |
| 5 | `runtime-initialization` | 恢复后台领域 | 无 |

`start()` 幂等，重复调用复用同一次启动；启动期间由初始化追加注册的步骤（触发源、Telegram 停止端口）按索引继续遍历。信令网关在监听步骤才挂载，构造与 Run 存储恢复期间不挂载；实际监听端口从 server 地址读取；只有生命周期回到 `running` 才打印服务地址。直接执行入口先安装 SIGINT/SIGTERM 再 `start()`，初始化期间即可响应关闭。

两类失败不阻止启动：`agent-run-store` 恢复失败只记录错误，纳入 Run 的执行接口保持关闭（503），就绪保持不可就绪；`runtime-initialization` 抛错被记录并标记初始化失败，HTTP 继续提供，就绪在一次完整初始化成功前保持不可就绪。

就绪判定：`/health` 只表示进程在应答；`/readiness` 要求三项同时满足——`lifecycle` 为 `running`、`initialization` 为 `completed`、`runStore` 在要求时 `ready`。不可就绪原因码：生命周期为 `lifecycle_starting`/`draining`/`lifecycle_closed`/`lifecycle_start_failed`/`runtime_not_attached`，初始化为 `initialization_pending`/`initialization_in_progress`/`initialization_failed`，Run 存储为 `run_store_unavailable`；未要求 Run 存储时为 `not_required`。Run 存储 `ready` 等于已启用且无持久化错误，启动恢复失败与运行期写入失败都会让它不可就绪。设备离线不会让 `/readiness` 失败，也不应触发容器重启；编排应用 `/readiness` 摘流量，而不是重启容器。

执行准入闸门：每次组装安装新闸门，关闭请求一到先关闭准入，早于第一个关闭步骤。此后纳入 Run 的入口在 `beginAgentRun` 拒绝（先于幂等重放与存储检查），返回 503 `AGENT_EXECUTION_SHUTTING_DOWN`；直接申请设备租约的入口在 `acquireMaaExecutionLease` 拒绝，返回 503 `MAA_EXECUTION_SHUTTING_DOWN`。两种拒绝都可重试，`details.reason` 携带关闭原因；携带相同幂等键的重放同样被拒绝，调用方应改为查询已有 run。闸门只描述本进程，不跨实例协调、不停止资源。读取类接口不经过闸门。维护命令在租约内使用独立长超时（`LA_PLUMA_MAA_MAINTENANCE_TIMEOUT_MS`，默认 15 分钟、上限 1 小时），`version` 等短查询维持默认时限；更新子进程以受管任务名登记，没有 Run 身份也会被关闭流程停止并等待退出。

draining：`close()` 第一次调用即进入 `draining`——拒绝注册新步骤，启动循环不再开始新步骤并取消启动端口 signal；draining 期间或之后的启动请求被拒绝；被取消的启动步骤只有非取消错误才记为启动问题；触发源注册表拒绝新的 cron/自动更新注册，已排队回调被跳过并计数，已开始的流程仍由实际执行结算；重复关闭（含重复信号）复用第一次的 Promise 与摘要。

关闭预算默认 10 秒，从第一次关闭请求或启动回滚开始统一计算；等待初始化退出与全部逆序释放共用同一截止时间。初始化等待分一份份额，超时记录 `<step>:start` 的 `timeout` 并继续释放；每个关闭步骤按剩余预算均分，预算耗尽仍调用释放端口并传已取消 signal 与零预算；单步失败只记录、不阻断后续。只有 `close` 的步骤（`webrtc-preview`、`execution-shutdown`）注册时即纳入回收；带 `start` 的步骤在实际受理时才纳入。

关闭顺序固定为：**后台触发源与轮询 → 执行收尾 → HTTP 传输 → 预览资源**。

- 执行收尾：对本实例记录的活动 run 写停止意图，作业集 run 先经集合会话；任务进程先 SIGTERM，预算不足升级 SIGKILL（默认等待 1500ms，受剩余预算约束）；没有 Run 身份的进程/流程按 300ms 节流重试停止；以 25ms 轮询结算，执行器写出的实际结果优先。截止时仍未结算的 run 记 `interrupted`（`recovery.source=server_shutdown`），绝不写成成功；返回前等待 Run 存储落盘（预留 min(300ms, 预算/3)），落盘失败使该步骤失败。
- HTTP 传输关闭先停止接受新连接并等待在途响应；响应结束后回收转空闲的 keep-alive 连接；只有预算耗尽才强制断开并记 `timeout`。信令网关与传输作为同一资源释放，网关关闭失败仍执行 HTTP 排空。
- 预览关闭：置关闭标记、abort 在途等待、取消 viewer 回收计时器、终止本实例的信令/TURN/Agent 部署/构建子进程，等待启动队列排空后兜底 SIGKILL；不通过 ADB 清理设备端 Agent，也不触碰无所有权记录的外部资源。

后台触发源：运行时初始化在读取任何持久配置前先挂接调度停止端口，即使没有配置或恢复失败也能停止之后经 API 注册的 cron/自动更新；随后清理确认过期且持有进程已不存活的动态任务残留目录（失败只警告），再并行读取通知、自动化任务与自动更新配置并逐项恢复，各领域独立记录成功位与失败原因。恢复只注册触发源，不执行流程。定时计划仅在持久配置启用时恢复；同一 `scheduleId` 的重复配置原子替换：任一时间点启动成功即切换到新注册并销毁旧注册；全部启动失败时保留上一份有效注册；部分成功时替换照常生效，缺失时间点通过返回的 `times` 报告，旧 job 销毁失败时返回 `success:false` 与逐时间点错误。用手动触发经 `executeScheduledTaskFromCron` 创建 `run_daily_flow`，与 HTTP 入口共用租约与准入。关闭步骤 `scheduled-triggers` 调用 `stopAll('runtime-close')`，销毁失败使本步骤失败但不阻断其它领域。

Telegram：只有渠道启用且配置了 `botToken` 与 `chatId` 时，先注册 `telegram-bot` 关闭步骤再启动轮询；挂接失败则本次不启动，避免出现关闭流程无法回收的后台长轮询。关闭中止在途 `getUpdates`、轮询间隔与命令内等待，停止后不再派发迟到命令；重复初始化或改配置只保留一个轮询会话。

启动回滚：步骤抛错时生命周期进入 `start-failed` 并置 draining，以 `start-rollback` 逆序释放已受理/已登记资源，再抛 `RUNTIME_LIFECYCLE_START_FAILED`；组装入口的 `start()` 捕获后调用 `runtime.close('start-failed')`（同时关闭准入）再重新抛出。回滚与后续关闭复用同一次释放及结果。

关闭摘要含 `reason`、`state`、`ok`、`deadlineMs`、`durationMs` 与逐步骤结果（`closed`/`failed`/`timeout`、耗时、失败信息）；全部 `closed` 才 `ok=true`。重复信号复用同一次关闭；结束后有非 `closed` 步骤则非零退出并打印失败步骤，否则 0。异常退出（崩溃、`kill -9`）没有关闭流程，由下次启动把残留活动记录转 `interrupted`（`server_restart`）。

## 持久化

### 路径与写入基元

- 应用内路径由 `resolveAppPaths` 解析，锚定模块位置、与 cwd 无关、导入无副作用。应用持久数据根目录为 `apps/server/data`（不入库）；养成数据目录默认相同，可由 `LA_PLUMA_TRAINING_DATA_DIR` 重定向。应用路径分五类互不混用：持久数据、内置/解析数据、临时目录、前端产物、外部 MAA 路径。
- 外部 MAA 的配置/数据/状态目录按平台与 XDG 约定解析；MAA 主日志默认 `<状态目录>/debug/asst.log`。
- JSON 写入是临时文件加原子替换：同目录独占创建 `.tmp`、fsync、`rename`、fsync 目录；失败清理临时文件，原内容不变。同一路径的写入、读改写与删除按路径排队串行；`updateJsonFile` 把读取、更新、写回作为同一排队单元，并发读改写不互相覆盖。
- JSON 读取：缺失返回调用方默认值；语法损坏抛 `JsonFileParseError`，与磁盘 IO 失败可区分。
- 执行租约锁文件不用替换写入，而是 `link()` 原子发布：完整内容先写临时文件再硬链接，目标已存在即失败，锁文件可见即完整 JSON。
- 多数持久模块在导入时读取环境变量绑定路径，覆盖变量须在导入前生效；Run 存储的 `LA_PLUMA_AGENT_RUN_STORE` 在 `initializeAgentRunStore` 时读取，可在启动前注入。

### 数据类别

| 数据 | 所有者 | 默认位置 / 覆盖 | 恢复语义 |
| --- | --- | --- | --- |
| Run 与幂等记录 | `agentRunService` | `apps/server/data/agent-runs.json`；`LA_PLUMA_AGENT_RUN_STORE` | 启动恢复并逐字段校验；损坏 fail-closed |
| 用户配置（白名单） | `configStorageService` | `apps/server/data/user-configs/<类型>.json` | 缺失按 `null`；损坏读取报错；启动恢复通知/自动化任务/自动更新 |
| 养成队列与设置 | `operatorTrainingStore` | `<trainingDataDir>/user-configs/training-queue.json` | 非法条目忽略；语法损坏抛错 |
| 自动化任务配置 | `operatorTrainingStore` | `<trainingDataDir>/user-configs/automation-tasks.json` | 结构无效抛错，不覆盖原文件 |
| 养成数据快照 | `operatorTrainingStore` | `<trainingDataDir>/` 下 `materials.json`、`material-formulas.json`、`operator-materials.json`、`depot.json`、`operbox.json` | 结构不符回退空表 |
| 掉落记录 | `dropRecordService` | `apps/server/data/drop-records/<YYYY-MM-DD>.json`；`LA_PLUMA_DROP_RECORDS_DIR` | 写入遇损坏 fail-closed；读取历史跳过损坏日 |
| 作业集/活动完成进度 | `copilotPlanService`、`activityCompletionService` | `copilot-progress.json`；`activity-copilot-progress.json`（各有覆盖变量） | 损坏抛错，不静默清零 |
| 本地导入作业 | `copilotFileService` | `apps/server/data/copilot-imports/<uuid>.json`（`0o600`） | 不恢复；每次上传新建，不自动清理 |
| 干员台词 | `operatorQuotesService` | `apps/server/data/operatorQuotes.json`；`LA_PLUMA_OPERATOR_QUOTES_STORE` | 缺失用内置兜底；损坏读写报错，不用兜底覆盖 |
| 执行租约 | `executionCoordinatorService` | `apps/server/data/maa-execution.lock`；`LA_PLUMA_MAA_LOCK_FILE` | PID 存活即占用；不存活可回收；无法解析按 `unknown` |
| MAA 日志与调试截图 | MAA CLI 产物；`maaLogFileService` 只读 | `maa dir log` 的日志目录；MAA 状态目录 `debug/` | 不恢复；检查点仅在内存 |
| MAA profile 与实例选项 | `maaConfigService` | `maa dir config` 下 `profiles/<profile>.toml` | 在 MAA 侧持久化；按 section 合并，未知 section 保留 |
| 更新渠道与资源源 | `updateChannelService`、`resourceSourceService` | 同一配置目录的 `cli.toml` | 在 maa-cli 侧持久化；凭据只落本地，HTTP 只回显形态 |
| 自定义基建排班 | `infrastScheduleService` | `maa dir config` 下 `infrast/*.json` | 读取返回原文；保存前按 Core 协议校验并原子替换，未知扩展字段保留 |

`<trainingDataDir>` 默认 `apps/server/data`；`LA_PLUMA_TRAINING_DATA_DIR` 同时重定向养成队列、自动化任务与养成数据快照。

### Run 存储与幂等记录

- 磁盘快照为单文件 `{version, savedAt, runs[]}`，版本固定 `1`。状态变更只置脏标记，由微任务排队原子写盘；控制器、调度入口与关闭收尾在关键点显式 flush。
- 启动恢复逐字段校验身份、状态、时间戳与序号；重复 `runId`/`sequence`/幂等键、版本不符或缺终态时间戳都抛不可重试的 `AGENT_RUN_STORE_INVALID`。恢复时所有活动 run 转 `interrupted`（`error.code=AGENT_RUN_INTERRUPTED`、`reason=server_restart`），不自动续跑；随后按保留策略清理终态。
- 损坏 fail-closed：语法损坏、形状或版本不符使初始化失败，纳入 Run 的执行接口与 `/readiness` 保持不可用，不删除或重建文件绕过。
- 运行期写入失败记录持久化错误并使后续准入 flush 失败，返回可重试的 `AGENT_RUN_PERSISTENCE_FAILED` 或不可重试的 `AGENT_RUN_STORE_INVALID`。
- 终态保留 24 小时或 500 条先到先淘汰；淘汰后按 `runId` 查询 404，同幂等键请求创建新 run。幂等键按 `operationId` 分区持久化：同键同输入跨重启重放原 run，同键不同输入 409。

### 用户配置与养成数据

- 类型白名单固定为 `activity-cache`、`auto-update`、`automation-tasks`、`combat-tasks`、`notification`、`roguelike-tasks`、`training-queue`，与磁盘 `<类型>.json` 一一对应；白名单外读写拒绝，`getAllUserConfigs` 也只收集白名单文件。
- 载荷只要求顶层 JSON 对象，不收窄字段。`saveUserConfig` 整份覆盖；`updateUserConfig` 是排队读改写；跨调用“先 load 再 save”不构成原子读改写。
- 读取缺失返回 `null`，损坏返回错误 envelope、不返回部分内容；删除不存在也按已完成。
- 启动恢复通知、自动化任务与自动更新并重新注册定时任务，只注册不执行。
- 队列文件含 `queue`、`settings`、`lastUpdated`，未知顶层字段原样回写；缺 `operatorId` 的条目忽略并告警，语法错误抛错。`queueRevision` 是条目列表的 SHA-256，计划应用必须校验；计划不落盘，应用前按连接 profile 的客户端类型、游戏日与活动窗口重新校验，失效返回 409 且零写入。
- 自动化任务配置读取校验最小结构（对象、`taskFlow` 数组、任务 `params/stages` 形态），无效抛错；写回整体替换但不丢弃未读取字段。
- 养成数据快照结构不符按空表并告警，不抛错。`operbox.json` 可带 `allOpers`（识别目录，含 `owned` 与多语言名）、`operTotal` 与 `recognition`；`recognition.status` 是写入时唯一完整度信号，读取不从目录存在与否反推，缺该字段按部分识别处理，`allOpers` 缺失不视为损坏。
- 仓库/干员识别缓存只接受当前任务链最后一条 `details.done=true` 的载荷；未完成、跨事件或上一轮旧结果不写盘，保留上一份完整快照。

### 掉落、进度与日志

- 掉落按天一文件，业务日期取 `TZ`（缺省 `Asia/Shanghai`）；单次记录经 `updateJsonFile` 排队读改写并增量累加当日汇总。写入遇不可解析文件按失败，不覆盖或清空历史；读取历史单日损坏只跳过并告警。
- 旧记录缺 `source`/`mode` 补 `fight`/`normal`；历史查询天数夹取 1–365。作业集/队列记录（`source:'copilot'`）只在解析出关卡理智时带 `sanity`，解析不到省略而非写 0。后加字段 `recordKey`（同日幂等键）、`sanityBefore`、`maxSanity` 均可选，旧记录缺失或类型不符按缺省处理，不判损坏。
- 统计材料表同时接受旧数组与 `{materials, recipes, stageSchedule}` 对象：对象按物品 id 取值，条目缺 `iconId` 时回退物品 id 作为图标键，统计条目另带独立 `id`；旧数组无 `id` 时客户端回退图标键。无法解析时返回空映射并按路径只告警一次。
- copilot 进度是单文件多键的读写共享状态，原子替换与完整读改写由 fileHelper 承担；activity 进度只读历史数据，供 `/api/agent/activity` 的 completion 展示。读取值显式为 `unknown`，由领域服务收窄；损坏抛可识别错误，不静默清零。
- 本地导入文件写入 `copilot-imports/`，展示名只存在于响应；上传副本在队列执行前由服务端重新读取并写入队列计划目录，不供 maa-cli 直接读取。目录无自动清理；迁移前记录的旧绝对路径条目应移除后重新导入。
- 干员台词：自定义文件缺失视为未自定义，读取返回内置兜底；首次写入把兜底连同变更落盘。文件存在但解析失败或顶层不是数组视为损坏，读写报错，绝不用兜底覆盖。
- MAA 日志与调试截图只读；目录解析、文件边界、读取上限、内存检查点与手动清理规则见[日志文件边界与检查点](../../architecture/backend-integrations.md#日志文件边界与检查点)。

### 单实例与备份

- Run 存储是单实例语义，不得让多个 Node 进程共用同一份 Run 文件；fileHelper 路径队列与 Run 去重只在单进程生效。跨进程互斥只覆盖设备变更权：协作进程经锁文件竞争，PID 存活即占用，无法解析按 `unknown` 拒绝。
- 全部应用持久数据默认集中在 `apps/server/data`，目录不入库。整目录复制即可带走默认位置的 Run、用户配置、掉落与进度；使用覆盖变量的部署需同步移动对应文件。从目录迁移前的版本升级时先停服务并备份旧 `server/data/`，再把仍留在旧目录的数据移到 `apps/server/data/`，同名文件先核对内容。
- Run 存储版本固定 `1`，不支持旧版本自动迁移；升级格式必须能读旧文件或提供迁移路径，不支持时 fail-closed，不得删文件绕过。该文件逐字段严格校验，手工编辑易触发 `AGENT_RUN_STORE_INVALID` 并关闭执行接口；备份或替换应在服务停止时进行。
- 前向兼容面：养成队列与自动化任务回写保留未识别顶层字段；用户配置载荷不限字段；掉落旧条目缺 `source`/`mode` 自动补默认值。新增字段沿用同一策略。

## 验证

服务端检查从仓库根目录执行：`pnpm --filter la-pluma-next-server guardrails`（分层、依赖环、any/抑制/双重断言）、`check`（`node --check` 逐文件语法）、`typecheck`（覆盖全部 TS，源码目录出现 JS 即失败）、`verify`（汇总）。CI 把客户端检查、客户端构建与服务端检查拆成并行任务；`/api` 边界、持久化格式、执行生命周期与关闭流程需要真实链路人工核对。
