# 架构与技术栈

La Pluma Next 是面向《明日方舟》自动化的本地 Web 控制台：前端负责配置、编排与可视化，Go 服务端通过 purego 直接调用长期存活的 MaaCore 会话，使用 ADB 截图与设备探活，并以 SQLite 保存所有应用状态。

## 前后端边界

- 前端构建产物内嵌到 Go 二进制中，由 `apps/server/internal/httpapi/webui.go` 在配置的 base path 下提供静态资源与 SPA 回落；`/api`、`/health`、`/readiness`、`/game-assets` 保持在根路径，旧 `/webrtc-signaling` 前缀保留为 problem+json 404。
- HTTP API 在 `/api` 下以 `Authorization: Bearer` 鉴权，使用 chi + Huma v2；`GET /api/openapi.json` 由 Huma 生成，是字段级契约唯一事实来源，前端通过生成契约驱动类型化客户端调用，各域适配器把 wire 形状映射为界面模型。旧 `/api/agent/*` 兼容层已删除。接口概览见 [HTTP API 与 OpenAPI](../api/http.md)，服务端装配与持久化见[服务端运行时与持久化](backend-runtime.md)。
- 一次设备执行由服务端 Run 表示；HTTP 受理、进程空闲、断网或页面卸载都不构成完成信号，状态机与停止边界见[执行身份与生命周期](execution.md)。

## 技术栈

前端使用 React 19、TypeScript、Vite 8、Tailwind CSS v4（`@tailwindcss/vite`）、Framer Motion、React Router 7、Zustand、TanStack Query 5 与 PWA `autoUpdate`。后端使用 Go 1.26.10+（`CGO_ENABLED=0` 构建）、`packages/maa-go` purego 绑定、chi、Huma v2、Pion WebRTC（纯 Go）、`modernc.org/sqlite` + Bun ORM + goose 迁移、robfig/cron/v3、飞书 Go SDK。依赖版本以各 `go.mod` 与 `package.json` 为准；`packages/maa-go` 保持独立 module 的 `go 1.25.0` 语言下限与 `toolchain go1.26.9` 兼容窗口，`apps/server`、`go.work` 与 CI 固定 Go 1.26.10。

## 代码边界

- 前端生产源码按 `app → pages → features → shared` 组织；依赖方向、公开面、状态所有权与生命周期见[前端架构与所有权](frontend.md)，遮挡层与视觉规则以根 [DESIGN.md](../../DESIGN.md) 为唯一来源，数据层契约见[前端数据层](data.md)。
- Go 服务端入口只解析参数并调用 `internal/app`；依赖方向为 `cmd/server → app → httpapi/usecase/adapters/infra`，`httpapi → usecase → domain`，由 `cmd/archcheck` 静态检查。`domain/run` 是 Run/Step 状态与终态判定的唯一所有者；适配器负责 MaaCore、ADB、文件与外部网络边界。
- 领域类型归各 `features/<domain>/types/`，不集中到 `shared/types/`。
- `packages/maa-go/` 是独立 Go module，通过 purego 调用 MaaCore 的 C ABI；它不是 Node 包，不进入 pnpm workspace。两个 Go module 由根 `go.work` 串联，用法与部署方式见 [maa-go README](../../packages/maa-go/README.md)，公开契约见 `doc.go`。
- 领域接口边界见 [backend-runtime](backend-runtime.md)、[backend-integrations](backend-integrations.md)、[execution](execution.md) 及 `docs/specs/domain/`。

## 验证入口

`pnpm verify` 汇总客户端 guardrails/lint/stylelint/tsc/build/precache 与 Go 格式、golangci-lint 静态分析、构建、vet、archcheck；镜像构建在 CI 中执行根路径/子路径 startup smoke。静态护栏只证明依赖方向与字面约束，不证明运行时所有权；执行生命周期、设备链路与视觉交互需要真实链路或浏览器人工核对。
