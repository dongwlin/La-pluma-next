# HTTP API 与 OpenAPI

本文件说明 Go 服务端的 HTTP 传输约定、鉴权、错误语义与资源族边界；不拥有字段级 schema、枚举、端点参数与业务实现，这些以运行中的 `GET /api/openapi.json`、`GET /api/task-types` 与服务端代码为唯一事实来源。

## 基础约定

- Base path 默认 `/`；设置 `LA_PLUMA_BASE_PATH` 后前端壳挂在 base path 下，API 与探针仍在根路径 `/api`、`/health`、`/readiness`、`/game-assets`；旧 `/webrtc-signaling` 前缀保留为 problem+json 404，其他未定义路径返回 `request.not_found`。
- 成功响应 `2xx` 返回裸资源（无 `{success,data}` envelope）；错误统一 `application/problem+json`（RFC 9457），包含 `type`、`title`、`status`、`detail?`、`instance`、`code`、`requestId`、`retryable`、可选 `errors[]`（仅 `pointer`/`code`/`message`，不回显请求值）与可选 `details`（服务端生成的结构化原因）。所有 `/api` 响应 `Cache-Control: no-store`，成功与失败都带 `X-Request-Id`。
- 稳定错误码按域命名空间区分（鉴权、校验、配置/训练、Run、执行占用、维护、预览等）；具体码、状态与 `retryable` 以 OpenAPI 与服务端错误定义为准。训练计划过期等结构化原因通过 problem+json 的 `details` 传递，客户端按原因分支而非解析文案。
- 鉴权使用 `Authorization: Bearer <token>`。`LA_PLUMA_TOKEN` 等价于单个 admin token；也可由 `LA_PLUMA_TOKENS` 或 `LA_PLUMA_TOKEN_FILE` 提供多 token 与 `admin`/`execute`/`read` 角色。token 为可选保护：未配置任何 token 时不校验令牌，所有请求按本地管理员访问；配置 token 后缺少或无效 token 返回 401 `auth.unauthorized`，角色不足返回 403 `auth.forbidden`。
- 默认不启用 CORS；显式 `LA_PLUMA_CORS_ORIGINS` 仅启用 allowlist 且不带凭据，CORS 不是鉴权。
- 角色要求在每个 operation 声明：`read` 只读，`execute` 可创建/停止 Run 与设备操作，`admin` 可改配置、计划、通知、维护更新等。任务目录与 OpenAPI 接口返回 Core 任务类型、参数 schema、安全级别与结果类型，标为 deferred 的类型不进入前端目录；OpenAPI operation 带角色、安全级别与幂等属性元数据，字段级契约以它为准。

## Run 与执行

- Run 创建与查询的语义见[执行身份与生命周期](../architecture/execution.md)。创建 Run 必填 `Idempotency-Key`（格式与长度限制由 OpenAPI/校验定义）；幂等作用域按 token、operation 与 profile 隔离，同键同输入跨重启重放原 Run（响应头标记重放），同键不同输入冲突；设备忙返回冲突且不消耗幂等键。`dryRun` 只返回编译预览，不落库、不取设备；Fight 的非零资源消耗需要 admin 与显式许可。返回状态枚举、`paused` 边界与终态规则由该文档拥有。
- Run 查询支持按 active/terminal 过滤、limit 与 cursor；单 Run 资源与增量事件接口返回完整状态、计划、进度、结果、错误、恢复与 revision；`progress`/`result` 的具体形状以 OpenAPI、服务端投影与各领域文档为准。大型结果对外透明加载外置文件，不改变终态。
- 停止支持立即停止与 `afterCombat`（仅含肉鸽/生息演算步骤的 Run 受理），幂等；继续与跳过仅接受 `paused` 并遵循状态冲突语义。具体状态迁移、屏障与前端兼容别名由[执行身份与生命周期](../architecture/execution.md)拥有。
- 单 profile 的 taskFlow 执行端点创建独立 flow Run，不创建或引用计划、不产生链进度；计划执行端点创建按 profile 串行的 chain Run。两者都接受可选资源消耗许可并在编译出的步骤需要时要求 admin 权限；编译、周计划、每日一次与伪任务规则见[日常流程与定时触发](../specs/domain/scheduling.md)。

## Profile、Plan 与配置

- Profile 创建与列表返回执行配置与连接视图；更新为部分合并：省略的顶层字段保留原值，省略的连接/实例字段保留原值，未知字段原样保留，`instanceOptions` 按 key 合并而非整份替换；创建时仍为缺失连接字段补默认值。删除默认只删除配置及引用计划，保留 TOML、profile 数据目录、训练队列、每日标记与账户数据；显式 `deleteData=true` 且 `confirmDeleteData=true` 时在同一事务删除该 profile 的掉落记录、识别快照与作业集进度，提交后清理训练队列/每日标记/旧账户文件与 TOML，失败项以 `pendingCleanup` 返回。Active profile 始终至多且至少一个（存在 profile 时）。
- 服务启动后 profile 列表至少包含一个 active profile；空库启动自动创建「默认配置」及连接默认值的规则见[服务端运行时与持久化](../architecture/backend-runtime.md)。
- 旧 MAA profile 仅经导入接口从本机配置目录读取为 UUID profile；运行期不再读写 TOML。
- Plan CRUD、profileIds 顺序、失败策略与定时（执行时间点/暂停时间点）的结构以 OpenAPI 为准；计划与定时的主体和 schedule 单事务更新，定时更新触发对账；计划执行、任务流编译、游戏日、每日一次与调度生命周期见[日常流程与定时触发](../specs/domain/scheduling.md)。
- 配置文档通过 namespace 访问（`ui`、`automation`、`notifications`、`preview`、`maintenance`），写入使用 revision 乐观并发，冲突返回配置冲突错误；namespace 与校验规则以 OpenAPI/服务端为准。凭据只存服务端，不在日志、诊断或错误响应回显明文；资源源、渠道和自动更新的用户语义见[配置与跨平台支持](../guides/configuration.md)，服务端边界见[后端外部集成](../architecture/backend-integrations.md)。

## 领域资源族

各领域端点的路径、请求与响应字段由 OpenAPI 定义；领域语义与失败分档由以下文档拥有：

- 数据与识别（仓库、干员、掉落、开放关卡、活动、识别刷新与导出）：[统计与识别](../specs/domain/statistics.md)。活动表本地覆盖/在线缓存、缺失与旧快照的兼容规则以该文档为准。
- 养成（队列、候选、计划生成/应用/同步）：[养成](../specs/domain/training.md)。计划过期校验、事务边界、同步与刷新语义由该文档拥有。
- 作业（PRTS 搜索/详情/导入、作业集展开与进度重置）：[作业](../specs/domain/combat.md)。作业集进度写入与重置契约由该文档拥有。
- 设备与预览（设备发现/对账/连接、截图、预览会话）：[设备预览](../specs/domain/device-preview.md)。Host 限制、同源会话、快照按 profile 隔离与失败码边界见该文档及后端集成文档。
- 日志（实时与历史读取、保留与游标）：[日志](../specs/domain/logs.md)。日志会话仅页面会话，服务端按保留策略清理；读取参数与游标语义由 OpenAPI 与实现定义。
- 基建排班、通知、维护更新与内部自动事件：分别见[后端外部集成](../architecture/backend-integrations.md)与领域文档；凭据不回显、维护单飞与通知去重规则由后端集成文档拥有。参考数据状态经维护诊断查询，管理员可通过参考数据刷新端点强制刷新两组上游并返回最新状态；单侧失败保留另一侧结果，已有刷新进行中时复用该次刷新。字段、状态与端点定义以 OpenAPI 为准。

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

# 创建 Run 并查询/停止
curl -X POST "$BASE/api/runs" \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: run-1' \
  -d '{"steps":[{"name":"理智作战","type":"Fight","params":{"stage":"1-7","times":1}}],"profileId":"<uuid>"}'

curl -H "Authorization: Bearer $TOKEN" "$BASE/api/runs/<runId>"
curl -X POST "$BASE/api/runs/<runId>/stop" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"mode":"afterCombat"}'
```

真实设备执行依赖 MaaCore 与 ADB，HTTP 返回只表示受理或当前快照；完成只以 Run 终态为准。请求/响应字段与枚举请读取运行中的 OpenAPI 与任务目录；服务端内部边界见[服务端运行时与持久化](../architecture/backend-runtime.md)、[后端外部集成](../architecture/backend-integrations.md)与[执行身份与生命周期](../architecture/execution.md)。
