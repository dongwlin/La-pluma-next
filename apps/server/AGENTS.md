# Go 服务端开发指南

本指南拥有 `apps/server/` 的分层与所有权、目录级实现约束和验证边界；不拥有 HTTP、执行、持久化与集成的公开契约。

## 分层与所有权

- 模块是独立 Go module，经根 `go.work` 串联；入口 `cmd/server` 只解析参数并调用 `internal/app`；`internal/app` 是唯一组装根，拥有配置装配、实例锁、迁移、恢复模式、信号与关闭顺序。
- 依赖方向：`cmd/server → app`；`app → httpapi/usecase/adapters/infra`；`httpapi → usecase + infra`；`adapters → usecase + domain + infra`；`usecase → domain + infra`；`domain → domain + infra/{clock,id,fault}`；`infra → infra`。adapter 之间不跨族 import；`httpapi` 不直接访问 DB/Core/ADB。`domain` 与 `usecase` 不 import `net/http`、`database/sql`、`bun`、`os/exec`；`httpapi` 不 import `database/sql`、`os/exec`、`bun`、`maa-go`；`infra` 不 import `database/sql`、`os/exec`。
- `os.Getenv`/`LookupEnv`/`Environ` 只允许出现在 `internal/infra/config`；`os/exec` 只允许在 `adapters`；`cmd/archcheck` 用 `go list` 与 AST 强制上述规则并拒绝临时 package；仓库约定不提交 `_test.go`。
- `domain/run` 是 Run/Step 状态与终态判定的唯一所有者；`usecase` 只编排状态迁移、设备占用、Core 调用与投影。HTTP、Core 回调、子进程 idle 或断网都不是完成信号。
- 单文件软上限 500 行；超过先拆文件，不先拆包。临时验证脚本不提交，结论写入交付说明。

## CorePort 与适配器

- `usecase.CorePort` 是消费者侧端口；`adapters/maacore` 经 `packages/maa-go` 维护长期 `Core`/`Session`：加载基础资源、首次连接 PlayCover 时向同一 Core 追加 `platform_diff/iOS`、按 profile 连接参数重建 Session，并在会话故障时标记 Core 毒化与通知设备服务。维护重载关闭执行准入、等待在途 Run 排空，关闭 Session、卸载旧库并重新打开 Core/资源，事件与故障通道保持稳定；失败保留旧库或进入 Core 不可用降级。不得在生产路径保留 fake Core 实现。
- 其余适配器持有各自外部边界：`adapters/adb` 负责 ADB 探活、`exec-out screencap -p` 截图与设备/本地端口发现；`adapters/emulator` 负责 Waydroid/PlayCover 运行时启动、停止与发现；`adapters/files` 负责每 Run JSONL 日志、任务文件解析与只读干员/游戏资源；`adapters/preview` 负责内置 Pion WebRTC 与内嵌 scrcpy-server 实时预览，不依赖外部预览服务；维护、通知、PRTS 与 SQLite 边界归各自 adapter。

## 持久化与迁移

- 唯一应用状态库是 `<LA_PLUMA_DATA_DIR>/state.db`（`modernc.org/sqlite` + Bun）；`goose_db_version` 是版本真相，前向迁移 v1–v6 已冻结，只能追加前向迁移。旧 JSON 只读、不移动、不改写（v3 回放清理 `.execution-profiles-migration.json` 例外）；备份/恢复与 `--recover` 静态恢复页按迁移与运行时契约执行。

## HTTP 与安全

- HTTP 栈固定为 chi + Huma v2；Huma `/api/...` operation 必须经 `registerOp` 声明 operationId、角色、安全级别与幂等属性，`GET /api/openapi.json` 由 Huma 生成并在启动自检中校验唯一性与计数；前端构建产物内嵌到 `internal/httpapi/web/dist`，未定义 API 路径与原 `/api/agent`、`/webrtc-signaling` 前缀返回 problem+json 404。
- 错误统一 `application/problem+json`，`errors[]` 只含 `pointer`/`code`/`message` 且不回显请求值；绑定地址、可选 token/角色、CORS、`no-store`、幂等键与资源消耗审计按 HTTP API 与运行时契约实现。无 token 开放本地管理员访问、配置 token 后的 Bearer 与角色校验及 401/403 行为均属于对外契约，不得改动。

## 发布与部署

- `cmd/server` 支持 `core`/`resource` 安装与 `core verify` 子命令；维护更新在当前进程内重载 Core/资源而非重启进程；`startup-state.json` 连续 3 次启动失败进入恢复模式。镜像只提供 `lpn-server`（内嵌前端产物与预览资产）及 ADB/git 等运行依赖，entrypoint 以 root 修复挂载卷属主后用 setpriv 降权。

## 验证

以下命令在仓库根目录执行（`archcheck` 也接受在 `apps/server` 下运行）：

| 目的 | 命令 |
| --- | --- |
| Go 构建 | `CGO_ENABLED=0 go build ./apps/server/...` |
| Go 静态检查 | `CGO_ENABLED=0 go vet ./apps/server/...` |
| Go 静态分析 | `golangci-lint run ./apps/server/... ./packages/maa-go/...` |
| 分层/护栏 | `go run ./apps/server/cmd/archcheck` |
| 格式检查 | `gofmt -l apps/server` |

仓库不维护自动化回归测试；行为与真机结论只能来自一次性验证与真实链路观察，脚本不入库。

## 延伸阅读

按任务读取所需契约，不必一次读完。

| 入口 | 用途与阅读时机 |
| --- | --- |
| [服务端运行时与持久化](../../docs/architecture/backend-runtime.md) | 调整装配顺序、就绪/恢复/关闭、执行准入、SQLite 持久化或迁移边界时 |
| [后端外部集成](../../docs/architecture/backend-integrations.md) | 调整 MaaCore、ADB、设备运行时、文件/资源、维护/通知或内置预览边界时 |
| [执行身份与生命周期](../../docs/architecture/execution.md) | 修改 Run 状态机、停止/继续/跳过、计划链、设备占用或恢复语义时 |
| [日常流程与定时触发](../../docs/specs/domain/scheduling.md) | 修改任务流编译、计划执行、cron 注册或每日/每周跳过时 |
| [设备预览](../../docs/specs/domain/device-preview.md) | 修改快照轮询或内置 WebRTC/scrcpy 会话时 |
| [HTTP API 与 OpenAPI](../../docs/api/http.md) | 新增或修改公开端点、字段契约、错误码、鉴权与幂等时 |
| [迁移、回滚与恢复](../../docs/guides/migration.md) | 调整旧数据迁移、备份恢复或恢复模式时 |
| [部署指南](../../docs/guides/deployment.md) | 修改容器、启动参数、环境变量或 HTTPS/反代部署时 |
