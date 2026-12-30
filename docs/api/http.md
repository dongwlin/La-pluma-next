# HTTP API 与 OpenAPI

本文件说明 Go 服务端的 HTTP 契约、鉴权、Run 执行与领域端点分组；字段级 schema 与枚举以运行中的 `GET /api/openapi.json` 和 `GET /api/task-types` 为唯一事实来源。

## 基础约定

- Base path 默认 `/`；设置 `LA_PLUMA_BASE_PATH` 后 API 仍挂在**根路径** `/api`、`/health`、`/readiness`、`/game-assets`，前端壳挂在 base path 下；旧 `/webrtc-signaling` 前缀保留为 problem+json 404。
- 成功响应 `2xx` 返回裸资源对象（无 `{success,data}` envelope）；错误统一 `application/problem+json`（RFC 9457），包含 `type`、`title`、`status`、`detail?`、`instance`、`code`、`requestId`、`retryable`、可选 `errors[]`（只含 `pointer`/`code`/`message`，不回显请求值）与可选 `details`（服务端生成的结构化原因，如 `training.plan_stale` 的 `reason`，以及除 `queue_revision` 外的 `gameDate`/`planGameDate`/`clientType`/`planClientType`/`closedStages`）。所有 `/api` 响应 `Cache-Control: no-store`，成功与失败都带 `X-Request-Id`。
- 鉴权：`Authorization: Bearer <token>`。设置 `LA_PLUMA_TOKEN`（等价 `id=default, role=admin`）或 `LA_PLUMA_TOKENS`/`LA_PLUMA_TOKEN_FILE`（JSON `{"tokens":[{"id","token","role"}]}`，角色 `admin`/`execute`/`read`）。非回环监听必须配置 token；无 token 的本地模式只允许回环来源、字面回环 Host 且无转发头，使用 `--allow-local-admin` 时可放行同机反向代理（仍要求回环来源）。角色要求在每个 operation 声明：`read` 只读，`execute` 可创建/停止 Run 与设备操作，`admin` 可改配置、计划、通知、维护更新等。
- 默认不启用 CORS；显式 `LA_PLUMA_CORS_ORIGINS` 仅启用 allowlist 且不带 credentials。CORS 不是鉴权。
- 任务目录：`GET /api/task-types` 返回可用 Core 任务类型及其 JSON Schema、安全级别、结果类型；`GET /api/task-types/{type}` 返回单项。`Custom`/`SingleStep` 标为 deferred，不进入前端目录。

### 错误示例

```json
{
  "type": "https://la-pluma.local/problems/run-not-found",
  "title": "Run 不存在",
  "status": 404,
  "detail": "未找到指定 Run",
  "instance": "/api/runs/00000000-0000-4000-8000-000000000000",
  "code": "run.not_found",
  "requestId": "…",
  "retryable": false
}
```

稳定错误码按命名空间区分，例如 `auth.unauthorized`、`auth.forbidden`、`validation.invalid_argument`、`validation.resource_consumption_required`、`validation.after_combat_unsupported`、`config.revision_conflict`、`training.revision_conflict`、`training.plan_stale`、`run.not_found`、`run.state_conflict`、`execution.busy`、`maintenance.update_in_progress`、`maintenance.active_run`、`maintenance.reload_failed`、`maintenance.no_active_job`、`maintenance.job_mismatch`、`preview.snapshot_unavailable`、`preview.media_unavailable`、`preview.media_address_unavailable`、`preview.device_unavailable`、`preview.scrcpy_unavailable`、`preview.webrtc_unavailable`、`preview.session_limit`。旧 `/api/agent/*` 与 `/webrtc-signaling/*` 已删除，未定义路径返回 `request.not_found`。

## 接口分组

### 元信息与探针

| 方法与路径 | 说明 |
| --- | --- |
| `GET /health` | 进程存活；`{"status":"ok"}`，无需 token |
| `GET /readiness` | 服务可服务状态；200 `{"status":"ready"}` 或 503 `{"status":"not_ready"}`，无需 token，`no-store` |
| `GET /api/version` | 构建标识与 `apiVersion` |
| `GET /api/task-types`、`/api/task-types/{type}` | Core 任务目录与参数 schema |
| `GET /api/openapi.json` | OpenAPI 文档（`application/openapi+json`）；operation 带 `x-lpn-role`/`x-lpn-safety`/`x-lpn-idempotency` |

### Run 与执行

| 方法与路径 | 说明 |
| --- | --- |
| `POST /api/runs` | 创建并排队单个 profile 的 Run。请求体 `{steps:[{name?,type,params}], profileId?, onFailure?:"stop"|"continue", pauseAfterEach?, allowResourceConsumption?, dryRun?, copilotProgress?}`；`copilotProgress` 可选，绑定作业集条目与步骤：`{setId:string, entries:[{stepIndex, entryKey}]}`（`setId` 归一为数字作业集 id，`stepIndex` 为 0 基且必须指向 `steps`，`entryKey` 必须为 `itemIndex:copilotId:normal|raid`，越界/重复 stepIndex/非法 key 返回 422）；对应 Step 成功时服务端按 Run profile 写入 `copilot_progress`（失败/停止/跳过不写，暂停后 continue 成功的步骤照常写，重复写幂等更新完成时间），浏览器不参与；旧请求不含该字段行为不变。步骤字段只接受 `name`/`type`/`params`，周计划、`dailyOnce`、`sourceTaskKey`、伪任务与必填标记由 taskFlow/计划编译产生。必填 `Idempotency-Key` 头（1–128 位，首字符为字母数字，仅允许字母数字与 `._~:-`）；`dryRun:true` 返回 200 `PlanPreview` 不落库且不写进度；`Fight` 中 `medicine>0` 或 `stone>0` 需 admin + `allowResourceConsumption:true`（缺少显式许可返回 422 `validation.resource_consumption_required`，非 admin 返回 403 `auth.forbidden`）。状态枚举：`queued`、`running`、`paused`、`stopping`、`succeeded`、`failed`、`stopped`、`interrupted`；`paused` 仅在 `pauseAfterEach` 的 step 边界产生，关闭页面/断网不会完成或自动重试 Run。 |
| `GET /api/runs` | 列表查询，支持 `state=active`/`state=terminal`（省略为全部，其它值 422）、`limit`（1–200）、`cursor`；返回 `{items,nextCursor}` |
| `GET /api/runs/{runId}` | 完整 Run 资源：`id`、`operationId`、`state`、`profileId`、`planId`、`deviceKey`、`createdAt`、`startedAt`、`finishedAt`、`plan`、`progress`、`result`、`error`、`recovery`、`revision`、`links`。终态只由服务端状态决定 |
| `GET /api/runs/{runId}/events` | 增量事件/工具结果与游标 |
| `POST /api/runs/{runId}/stop` | 停止 Run，`{mode:"now"|"afterCombat"}`；`afterCombat` 仅 Roguelike/Reclamation 可用；幂等；`stopping` 与 `paused` 处理见服务端状态机 |
| `POST /api/runs/{runId}/continue` | 继续 `paused` Run（`pauseAfterEach` 的下一项）；冲突返回 `run.state_conflict` |
| `POST /api/runs/{runId}/skip` | 跳过 `paused` Run 的下一项/剩余项并继续或结算 |

Run `progress` 按步骤投影 `steps[]`、`currentStep`（1 基）、`totalSteps`、`currentType`、`planId`/`profiles[]`、`stopIntent`、`fight`、`roguelike`（含 `blackflow`）、`reclamation`、`copilot`、`operProgress`、`switchTheme`；`result` 包含 `completion`、`steps[]` 与 `summary`（`total/succeeded/failed/skipped/stoppedCount/unknown` 计数，`successCount/failedCount/skippedCount/durationMs`、`summaries/reports/actions/errors/warnings/taskResults`；`run_daily_chain` 另有 `planId/planName/totalProfiles/succeededProfiles/failedProfiles/pendingProfiles/stopped/profiles[]` 与可选 `message`）。大结果超过 1 MiB 外置到 `<LA_PLUMA_DATA_DIR>/results/<runId>.json.gz` 并在 `runs.result_ref` 记录相对路径/大小/SHA-256，读取接口透明加载外置结果，不影响终态。

### Profile、Plan 与配置

| 方法与路径 | 说明 |
| --- | --- |
| `GET/POST /api/profiles` | 列出/创建执行配置；创建返回 `Location` 与资源；`connection` 视图含 `runtimeStart`（`auto`/`manual`，默认 `auto`）与 `runtimeStop`（`never`/`onCloseDown`，默认 `never`） |
| `GET/PUT/DELETE /api/profiles/{profileId}` | 读取/更新/删除 profile；`PUT` 为部分更新，合并 `connection`/`instanceOptions`，省略字段保留原值、未知连接字段与实例选项保留；删除可选 `deleteData` + `confirmDeleteData`，`deleteData=false` 保留账户数据与 TOML，`deleteData=true` 同时删除该 profile 的 `drop_records`/`recognition_snapshots`/`copilot_progress`、训练队列/每日标记及旧文件/TOML，清理失败项在响应 `pendingCleanup` 返回；连接预设 `Waydroid`/`PlayCover` 的 `runtimeStart` 对账拉起与 `runtimeStop` CloseDown 停止由服务端应用 |
| `POST /api/profiles/{profileId}/activate` | 切换当前 active profile（至多且至少一个 active） |
| `POST /api/profiles/{profileId}/execute` | 以 `run_daily_flow` 执行该 profile 当前 `taskFlow` 的独立 Run（不创建或引用计划，不产生 `planId`/`profiles[]` 链进度）；必填幂等键；可选请求体 `{allowResourceConsumption?:true}`；服务端编译周计划/每日一次/伪任务与 Fight 多关卡；编译出的 Fight 含 `medicine>0`/`stone>0` 需 admin token；返回 202 裸 `RunView` 与 `Location` |
| `GET /api/profiles/import-candidates`、`POST /api/profiles/import` | 列出/导入 MAA 配置目录中非 UUID 的既有 profile TOML（只读输入） |
| `GET/POST /api/plans`、`GET/PUT/DELETE /api/plans/{planId}` | 计划 CRUD |
| `GET/PUT /api/plans/{planId}/schedule` | 计划定时（`enabled`、`times`、`pausedTimes` 等） |
| `POST /api/plans/{planId}/execute` | 以 `run_daily_chain` 执行计划；必填幂等键；可选请求体 `{allowResourceConsumption?:true}` 用于授权运行时动态展开的资源消耗步骤；按 `profileIds` 串行并保留链进度摘要 |
| `GET/PUT /api/config/{namespace}` | namespace 仅 `ui`、`automation`、`notifications`、`preview`、`maintenance`；PUT 接受 `{document, revision?}`，revision 冲突返回 `config.revision_conflict`；`ui` 校验 `operatorId` 属于可用干员目录（目录缺失/损坏时仅校验非空）且 `displayName`/`signature` 为字符串，`maintenance` 归一资源源（Git 固定系统 git、移除旧 `backend`/libgit2，MirrorChyan `checkInterval` 默认 600 且 0 表示每次检查）、Core 渠道与自动更新（`autoUpdate.enabled`/`updateCore`/`updateResource`/`warnOnFailure`，旧 `resourceSource.autoUpdate`/`warnOnUpdateFailure` 读取时迁移并移除）；凭据不回显在日志/错误 |

计划/任务流中的 `Fight` 条目支持 `params.stages` 数组（字符串或含 `stage`/`times`/`smart`/`pinned`/`trainingOperators` 的对象）；编译为每关一个 Fight Step，Plan 快照保留 `smart`/`pinned`/`trainingOperators` 标记而 Core 参数只含单关字段。`POST /api/runs` 的 `steps` 直接是 Core 任务类型与参数（如 `Fight`、`Recruit`、`Infrast`、`Roguelike`、`Reclamation`、`Copilot`、`SSSCopilot`、`ParadoxCopilot`、`Depot`、`OperBox`、`OperProgress`、`SwitchTheme`、`StartUp`、`CloseDown` 等）。`UserDataUpdate`/`DepotMaintain` 是任务流伪任务，不进入 `/api/task-types`，不能直接提交单步。任务流参数、周计划与 `dailyOnce` 在通过计划或配置 taskFlow 执行时由共享编译器展开为 Step 与标记。

### 领域端点

- **数据**：`GET /api/data/operators`（只读干员目录，资源缺失/损坏时返回空目录而非硬编码目录，缓存随资源重载失效）、`GET /api/data/depot`、`GET /api/data/operbox`（按 `profileId` 读取快照，无快照返回空数组/缺失状态；缺 `recognition` 或目录的旧快照按 `partial`）、`GET /api/data/drops`、`GET /api/data/drops/stats?groupBy=stage|item`（`from` 不得晚于 `to`）、`GET /api/data/stages/open`、`GET /api/data/activity`（读取服务端获取或本地覆盖的 `StageActivityV2.json`，按 `clientType` 选择对应节点，仅 Bilibili 映射 Official，其他区服节点缺失不回退国服；在线刷新失败且有缓存时返回 `stale` 与 failure，无数据返回 `unavailable`；`rerun` 兼容 `SSREOPEN` 与复刻文案，不返回活动完成进度）。
- **养成**：`GET /api/training/operators`、`GET/PUT /api/training/queue`、`POST /api/training/sync`、`POST /api/training/plan`、`POST /api/training/apply`。队列按 profile 隔离，`revision` 由队列成员与精英目标计算；`queue.get` 的 `flowSync` 按 profile taskFlow 中绑定任务是否存在与同步错误真实计算；队列 `PUT` 写入后自动同步已绑定的智能关卡并保留失败诊断，`POST /api/training/sync` 执行同一真实同步并返回 `{queueUpdated,queueRevision,flowSync,scheduleSync,...}`。应用计划校验 revision/游戏日/客户端类型/当前开放关卡，失败返回 409 `training.plan_stale` 且 `details` 携带 `reason` 与对应上下文字段（`queue_revision` 仅含 `reason`）；通过后按 `pinned + smart + normal` 写入绑定或首个作战任务的 `params.stages`，清理旧 `training-` 步骤与 `baseID#N` 拆分残留，事务提交 profile taskFlow 与设置并返回 `flowSync`/`scheduleSync`；`useMedicine`/`useStone` 写入 Fight `medicine`/`stone`。
- **Copilot**：`GET /api/copilots?document=&level=&operator=&orderBy=&page=&limit=`（`orderBy` 为 `hot`/`latest`/`views`，`latest` 映射上游 `order_by=id`，响应保留原值，非法值归一为 `hot`）、`GET /api/copilots/{id}`、`GET /api/copilots/stages`（PRTS `/arknights/level` 关卡目录 `[{stageId,code,name,category,zone}]`，服务端 30 分钟缓存、失败短暂回退旧快照，上游不可用 502）、`GET /api/copilot-sets/{id}?raid=&profileId=`、`POST /api/copilot-sets/{id}/reset-progress?profileId=`（admin/admin/idempotent；`profileId` 缺省解析 active profile，非法/不存在或没有可用 profile 返回 400/404；清空该 profile/set 的 `copilot_progress` 并返回 `{setId, profileId}`）、`POST /api/copilots/import`（`{name,content}`，2 MiB 上限，导入到服务端受管目录）。PRTS 只读请求每次尝试 15 秒超时，最多 2 次重试（退避 500ms 起指数增长），仅网络错误、超时和 HTTP 408/429/502/503/504 重试，普通 4xx 不重试，尊重调用 ctx 取消。
- **设备与预览**：`GET /api/device`、`POST /api/device/reconcile`（`confirm` 可省略或为 `true`，显式 `false` 返回 422；ADB 预设探活与截图，Waydroid 可解析运行时会话 IP，PlayCover 按运行时 TCP 状态判定；不调用 Core）、`POST /api/device/connect`（Core 连接）、`GET /api/device/discover?profileId=&adbPath=&address=&preset=&clientType=`（需要 execute 角色；`adb devices` 设备、常见本地模拟器端口与当前平台的 Waydroid/PlayCover 运行时项；返回 `{success,devices:[{address,state,details?,adbPath?,source}],message?}`，`source` 为 `adb`/`local-port`/`waydroid`/`playcover`，不启动运行时）、`GET /api/device/screenshot?source=preview&profileId=`（PNG；按 profile 读缓存快照，缺失时在已对账下按需抓取该 profile；未对账/无可用 profile 503 `preview.snapshot_unavailable`；PlayCover 预设 503）、`GET /api/device/preview?profileId=`（省略 profileId 用 active profile；返回 `{defaultMode,snapshotIntervalSeconds,snapshot,live:{serverRunning,devices,viewers,deviceViewers?,udpPort,note?},frameUrl}`）、`POST /api/device/preview/sessions`（同源实时预览建立；请求体 `{profileId?,deviceId?,offer:{type:"offer",sdp},scrcpyOptions?:{maxFps,maxSize,bitrate}}`，返回 `{sessionId,answer:{type:"answer",sdp}}`；Host 必须是 IPv4 字面量或已配置 `LA_PLUMA_PREVIEW_ADVERTISED_HOST`，否则媒体地址不可用；ADB 未授权/离线、scrcpy 部署启动失败、媒体端口不可用或并发上限返回对应 `preview.*` 503，PlayCover 预设 503，非法 offer/参数 422）、`DELETE /api/device/preview/sessions/{sessionId}`（幂等关闭会话，204；会话在 WebRTC 断连后也会自动回收）。旧 `/webrtc-signaling/api/login` 与 `/webrtc-signaling/connect_client` 已删除并返回 `404 request.not_found`。
- **日志**：`GET /api/logs?runId=&level=&taskchain=&subtask=&profileId=&from=&to=&keyword=&cursor=&limit=`；有 `runId` 且有 JSONL 文件时读 `<LA_PLUMA_DATA_DIR>/logs/<runId>.jsonl`，否则查有界内存 ring；无 `cursor` 返回最近 N 条匹配记录（来源顺序由旧到新），带 `cursor` 时按游标编码的序号增量返回后续记录；日志保留 7 天/500 MB。
- **基建排班**：`GET /api/infrast/schedules`（每项含 `size` 字节数，来自文件 stat）、`GET /api/infrast/schedules/{name}`、`PUT /api/infrast/schedules/{name}`；名称相对 `MAA_CONFIG_DIR/infrast/`，根目录 realpath 也须位于 MAA 配置目录内，路径逃逸/符号链接拒绝。
- **通知**：`GET/PUT /api/notifications`、`POST /api/notifications/test`；渠道注册顺序 `feishu` → `telegram`，扩展字段原样往返，凭据不回显；顶层与渠道同时启用时内部自动事件广播 Run 终态与计划链摘要，组件更新失败按 `autoUpdate.warnOnFailure` 通知。
- **维护**：`GET /api/maintenance/diagnostics`、`POST /api/maintenance/check-update`、`POST /api/maintenance/core-update`、`POST /api/maintenance/resource-update`、`POST /api/maintenance/cancel`；单飞 409、阶段含终态 `canceled` 与 `lastJob` 见维护说明。`check-update` 返回 Core/资源 `{currentVersion,latestVersion,available,error?}` 且单侧失败仍 200；`cancel` 请求体可选 `{jobId}`，无活动 Job 返回 409 `maintenance.no_active_job`、Job ID 不匹配返回 409 `maintenance.job_mismatch`，仅 `switching`/`reloading` 之前的阶段真正取消，之后只记录；Job 下载阶段可带 `progressPercent`（0–100）。成功后在服务进程内重载 Core/资源，失败保留旧版本或进入 Core 不可用降级态，不退出进程；手动 `check-update`/资源更新不受 MirrorChyan `checkInterval` 新鲜度跳过限制，自动资源更新在间隔内跳过，MirrorChyan 检查携带当前版本且版本相同只刷新标记不下载。

## 使用示例

```bash
TOKEN=change-me
BASE=http://127.0.0.1:3000

# 任务目录
curl -H "Authorization: Bearer $TOKEN" "$BASE/api/task-types" | jq .

# dryRun 预览：不取得设备、不落库
curl -X POST "$BASE/api/runs" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: preview-1' \
  -d '{"steps":[{"name":"理智作战","type":"Fight","params":{"stage":"1-7","times":1}}],"dryRun":true}'

# 创建 Run
curl -X POST "$BASE/api/runs" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: run-1' \
  -d '{"steps":[{"name":"理智作战","type":"Fight","params":{"stage":"1-7","times":1}}],"profileId":"<uuid>"}'

# 查询状态与停止
curl -H "Authorization: Bearer $TOKEN" "$BASE/api/runs/<runId>"
curl -X POST "$BASE/api/runs/<runId>/stop" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"mode":"afterCombat"}'

# 设备对账与连接
curl -X POST "$BASE/api/device/reconcile" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"confirm":true}'
curl -X POST "$BASE/api/device/connect" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{}'
```

真实设备执行依赖 MaaCore 与 ADB，HTTP 返回只表示受理或当前快照；完成只以 `GET /api/runs/{runId}` 的终态为准。代码内契约文档见[服务端运行时与持久化](../architecture/backend-runtime.md)、[执行身份与生命周期](../architecture/execution.md)。
