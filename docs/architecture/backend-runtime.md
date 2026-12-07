# 服务端运行时与持久化

本文件维护服务端 HTTP 装配顺序、探针与就绪、启动/关闭生命周期、执行准入，以及跨领域持久化不变量与 Run 存储契约；响应 envelope、错误码与请求 id 规则归 [Agent API](../api/agent.md#响应错误与-run)，领域数据语义归各领域文档。

## 请求装配顺序

`createLaPlumaApp(options)` 是唯一组装入口，顺序是不可拆的约束：

1. query parser 固定 `simple`；Express 5 的 `req.query` 是只读 getter。
2. CORS `origin:'*'` 只声明可跨域读取，不承担鉴权，预检先于鉴权；`/game-assets` 不参与 CORS，声明 `Cross-Origin-Resource-Policy: same-origin`。
3. 请求 id 中间件先于鉴权与请求体解析；格式、回显与错误日志规则见 Agent API。
4. 信令票据入口在 JSON parser 之前；同源与令牌边界见[部署指南](../guides/deployment.md#跨域与访问来源)与[设备预览](../specs/domain/device-preview.md#票据签发边界)，其余信令路径固定 JSON 404。
5. `/health` 与 `/readiness` 探针。
6. `/api` 内先鉴权再 JSON 解析；`/copilot-files` 使用独立解析上限，其余用默认 `express.json()`；匿名诊断限流、路由挂载、JSON 404 与统一错误出口都在这一层。
7. 生产静态资源最后挂载；`/api`、探针、`/game-assets` 与信令路径先跳出，其余走 SPA fallback，挂载点随 `LA_PLUMA_BASE_PATH` 偏移。

### 本地作业文件导入

浏览器文件选择与粘贴 JSON 都经 `POST /api/copilot-files` 上传；该入口不进入 Agent manifest/OpenAPI。

- 请求体 `{name?, content}`；`content` 是 UTF-8 字符串，不超过 2 MiB，解析后必须是含非空 `stage_name` 的 JSON 对象。
- `name` 只用于展示：缺失回退 `copilot.json`，去掉路径成分并统一 `.json`；落盘文件名固定 `<uuid>.json`，目录不自动清理。
- 成功 `data` 为 `{path, name, bytes, stage, stageId}`；`path` 是受管目录内绝对路径；解析不到代号时 `stage` 回退 `stageId`。
- 失败返回 400 `COPILOT_FILE_INVALID`，`details.reason` 标识校验项，不回显内容；超过请求上限返回 413。

## 探针与就绪

- `/health` 只表示进程在应答。
- `/readiness` 要求 `lifecycle=running`、`initialization=completed`、需要时 `runStore=ready` 同时成立，否则 503；带 `Cache-Control: no-store`，不探测 ADB/MAA 或外网。
- 原因码：生命周期 `lifecycle_starting`/`draining`/`lifecycle_closed`/`lifecycle_start_failed`/`runtime_not_attached`；初始化 `initialization_pending`/`initialization_in_progress`/`initialization_failed`；Run 存储 `run_store_unavailable`；未要求时为 `not_required`。
- 设备离线不会让 `/readiness` 失败。

## 启动、就绪与关闭

`createLaPlumaServer(options)` 同步解析端口与 HTTPS 配置（有效 HTTPS 选项用 `node:https`，否则 `node:http`），返回尚未监听的句柄。端口 `PORT` 缺省 3000、取值 0–65535；应用路径按模块位置锚定，与 cwd 无关。

生命周期步骤按固定顺序注册，关闭时逆序释放：

| 注册顺序 | 步骤 | start | close |
| --- | --- | --- | --- |
| 1 | `webrtc-preview` | 无 | 释放预览资源 |
| 2 | `agent-run-store` | 恢复 Run 存储 | 无 |
| 3 | `http-transport` | 挂载信令网关并监听 | 关闭网关并排空 HTTP |
| 4 | `execution-shutdown` | 无 | 执行收尾 |
| 5 | `runtime-initialization` | 恢复后台领域 | 无 |

`start()` 幂等；启动期间由初始化追加注册的步骤按索引继续遍历。信令网关在监听步骤才挂载；只有生命周期回到 `running` 才打印服务地址；直接执行入口先安装 SIGINT/SIGTERM 再 `start()`。

两类失败不阻止启动：`agent-run-store` 恢复失败只记录错误，纳入 Run 的执行接口保持关闭（503），就绪保持不可就绪；`runtime-initialization` 抛错被记录并标记初始化失败，HTTP 继续提供，就绪在一次完整初始化成功前保持不可就绪。

执行准入闸门：每次组装安装新闸门，关闭请求一到先关闭准入，早于第一个关闭步骤。此后纳入 Run 的入口在 `beginAgentRun` 拒绝（先于幂等重放与存储检查），返回 503 `AGENT_EXECUTION_SHUTTING_DOWN`；直接申请设备租约的入口在 `acquireMaaExecutionLease` 拒绝，返回 503 `MAA_EXECUTION_SHUTTING_DOWN`。两种拒绝都可重试，`details.reason` 携带关闭原因；同幂等键的重放同样被拒绝，调用方应改为查询已有 run。闸门只描述本进程，不跨实例协调、不停止资源；读取类接口不经过闸门。

draining：`close()` 第一次调用即进入 `draining`——拒绝注册新步骤，启动循环不再开始新步骤并取消启动端口 signal；期间或之后的启动请求被拒绝；被取消的启动步骤只有非取消错误才记为启动问题；触发源拒绝新的 cron/自动更新注册，已排队回调被跳过并计数，已开始的流程仍由实际执行结算；重复关闭复用第一次的 Promise 与摘要。

关闭预算默认 10 秒，从第一次关闭请求或启动回滚开始统一计算；等待初始化退出与全部逆序释放共用同一截止时间。初始化等待超时记录 `<step>:start` 的 `timeout` 并继续；每个关闭步骤按剩余预算均分，预算耗尽仍调用释放端口并传已取消 signal 与零预算；单步失败只记录、不阻断后续。

关闭顺序固定为：**后台触发源与轮询 → 执行收尾 → HTTP 传输 → 预览资源**。HTTP 传输先停止接受新连接并等待在途响应，响应结束后回收空闲 keep-alive，只有预算耗尽才强制断开并记 `timeout`；信令网关与传输作为同一资源释放。执行收尾见[执行身份与生命周期](execution.md#54-重启与关闭)，预览资源见[设备预览](../specs/domain/device-preview.md#关闭与排障)，后台触发源见[日常流程与定时触发](../specs/domain/scheduling.md)。

启动回滚：步骤抛错时生命周期进入 `start-failed` 并置 draining，以 `start-rollback` 逆序释放已受理/已登记资源，再抛 `RUNTIME_LIFECYCLE_START_FAILED`；组装入口的 `start()` 捕获后调用 `runtime.close('start-failed')`（同时关闭准入）再重新抛出。回滚与后续关闭复用同一次释放及结果。

关闭摘要含 `reason`、`state`、`ok`、`deadlineMs`、`durationMs` 与逐步骤结果（`closed`/`failed`/`timeout`、耗时、失败信息）；全部 `closed` 才 `ok=true`。重复信号复用同一次关闭；结束后有非 `closed` 步骤则非零退出并打印失败步骤，否则 0。异常退出（崩溃、`kill -9`）没有关闭流程，由下次启动把残留活动记录转 `interrupted`（`server_restart`）。

## 持久化

### 路径与写入基元

- 应用内路径由 `resolveAppPaths` 解析，锚定模块位置、与 cwd 无关、导入无副作用。持久数据根目录为 `apps/server/data`（不入库）；养成数据目录默认相同，可由 `LA_PLUMA_TRAINING_DATA_DIR` 重定向。路径分持久数据、内置/解析数据、临时目录、前端产物、外部 MAA 路径五类，互不混用。
- JSON 写入是临时文件加原子替换：同目录独占创建 `.tmp`、fsync、`rename`、fsync 目录；失败清理临时文件，原内容不变。同一路径的写入、读改写与删除按路径排队串行；`updateJsonFile` 把读取、更新、写回作为同一排队单元。
- JSON 读取缺失返回调用方默认值；语法损坏抛 `JsonFileParseError`，与磁盘 IO 失败可区分。
- 执行租约锁文件用 `link()` 原子发布：完整内容先写临时文件再硬链接，目标已存在即失败，锁文件可见即完整 JSON。
- 多数持久模块在导入时读取环境变量绑定路径，覆盖变量须在导入前生效；Run 存储的 `LA_PLUMA_AGENT_RUN_STORE` 在 `initializeAgentRunStore` 时读取，可在启动前注入。

### Run 存储与幂等记录

- 磁盘快照为单文件 `apps/server/data/agent-runs.json`（`LA_PLUMA_AGENT_RUN_STORE`），内容 `{version, savedAt, runs[]}`，版本固定 `1`。状态变更只置脏标记，由微任务排队原子写盘；控制器、调度入口与关闭收尾在关键点显式 flush。
- 启动恢复逐字段校验身份、状态、时间戳与序号；重复 `runId`/`sequence`/幂等键、版本不符或缺终态时间戳都抛不可重试的 `AGENT_RUN_STORE_INVALID`。恢复时所有活动 run 转 `interrupted`（`error.code=AGENT_RUN_INTERRUPTED`、`reason=server_restart`），不自动续跑；随后按保留策略清理终态。
- 损坏 fail-closed：语法损坏、形状或版本不符使初始化失败，纳入 Run 的执行接口与 `/readiness` 保持不可用，不删除或重建文件绕过。
- 运行期写入失败记录持久化错误并使后续准入 flush 失败，返回可重试的 `AGENT_RUN_PERSISTENCE_FAILED` 或不可重试的 `AGENT_RUN_STORE_INVALID`。
- 终态保留 24 小时或 500 条先到先淘汰；淘汰后按 `runId` 查询 404，同幂等键请求创建新 run。幂等键按 `operationId` 分区持久化：同键同输入跨重启重放原 run，同键不同输入 409。

### 用户配置存储

- 类型白名单固定为 `activity-cache`、`auto-update`、`automation-tasks`、`combat-tasks`、`execution-profiles`、`notification`、`roguelike-tasks`、`training-queue`，与磁盘 `apps/server/data/user-configs/<类型>.json` 一一对应；白名单外读写拒绝，`getAllUserConfigs` 也只收集白名单文件。
- 载荷只要求顶层 JSON 对象，不收窄字段。`saveUserConfig` 整份覆盖；`updateUserConfig` 是排队读改写；跨调用“先 load 再 save”不构成原子读改写。
- 读取缺失返回 `null`，损坏返回错误 envelope、不返回部分内容；删除不存在也按已完成。

### 执行配置与账户数据

- 执行配置文档为 `data/user-configs/execution-profiles.json`（`version: 2`），保存走原子替换并按服务内队列串行；`revision` 只由服务端递增。
- 账户级数据统一落在 `data/profiles/<uuid>/`：`depot.json`、`operbox.json`、`training-queue.json`、`copilot-progress.json`、`activity-copilot-progress.json` 与 `drop-records/`。所有账户数据路径只能经 `profileDataPathService` 获取，禁止在调用方拼接 `dataDir + 文件名`。游戏级数据（`materials.json`、`operator-materials.json`、`material-formulas.json`、`penguin-drop-data.json`、`operatorQuotes.json`、`activity-cache`）保持全局。
- maa-cli profile 与设备执行日志按设备隔离：执行子进程使用 `MAA_STATE_DIR=data/maa-state/<deviceKey>`，`deviceKey` 由连接地址摘要生成；同一地址的不同配置共享状态目录并继续串行。
- 首次读取配置时执行旧数据迁移：`automation-tasks.json` 转为一个 UUID 配置与一个 UUID 计划，`profiles/default.toml` 复制为 `profiles/<uuid>.toml`，旧 `depot`/`operbox`/`training-queue`/`drop-records` 复制到配置目录。旧文件保留、目标存在不覆盖，全部复制完成后才写配置文档，因此失败可重试且重复执行幂等。
- 删除配置默认只从文档移除，保留 TOML 与数据目录；显式删除数据必须同时传 `deleteData:true` 与 `confirmDeleteData:true`。UUID 不复用。

### 掉落与台词

- 掉落按配置隔离，默认 `apps/server/data/profiles/<uuid>/drop-records/<YYYY-MM-DD>.json`，业务日期取 `TZ`（缺省 `Asia/Shanghai`）；单次记录经 `updateJsonFile` 排队读改写并增量累加当日汇总。写入遇不可解析文件按失败，不覆盖或清空历史；读取历史单日损坏只跳过并告警。旧记录缺 `source`/`mode` 补 `fight`/`normal`，新增可选字段缺失按缺省处理。
- 干员台词：自定义文件缺失视为未自定义，读取返回内置兜底；首次写入把兜底连同变更落盘。文件存在但解析失败或顶层不是数组视为损坏，读写报错，绝不用兜底覆盖。

### 单实例与备份

- Run 存储是单实例语义，不得让多个 Node 进程共用同一份 Run 文件；fileHelper 路径队列与 Run 去重只在单进程生效。跨进程互斥只覆盖设备变更权：协作进程经锁文件竞争，PID 存活即占用，无法解析按 `unknown` 拒绝。
- 全部应用持久数据默认集中在 `apps/server/data`，目录不入库。整目录复制即可带走默认位置的 Run、用户配置、掉落与进度；使用覆盖变量的部署需同步移动对应文件。备份或替换 Run 文件应在服务停止时进行；从旧 `server/data/` 布局升级时先停服务、备份再迁移。
- Run 存储版本固定 `1`，不支持旧版本自动迁移；升级格式必须能读旧文件或提供迁移路径，不支持时 fail-closed，不得删文件绕过。该文件逐字段严格校验，手工编辑易触发 `AGENT_RUN_STORE_INVALID` 并关闭执行接口。
