# 架构与技术栈

La Pluma Next 是一个面向《明日方舟》自动化的本地 Web 控制台：前端负责配置、编排与可视化，后端调用 `maa` CLI、ADB、ScrcpyOverWebRTC 和本地 JSON 配置。

## 前后端边界

后端在 `/api` 下先认证再解析 JSON，主控制接口是 `/api/agent`（MAA 命令、任务状态、日志、截图、WebRTC、养成、调度、通知与数据接口）。另有 Web UI 专用的 `/api/copilot-files`（本地作业文件导入）、`/api/agent/config/user`（用户配置）和 `/api/operator-quotes`（干员台词）。新增功能优先接入 `/api/agent`；响应 envelope 与错误码见[Agent API](../api/agent.md)，服务端装配、启动与持久化见[服务端运行时与持久化](backend-runtime.md)。

执行不是 HTTP 请求或子进程：一次设备执行由服务端 Run 表示，状态只由 Run 终态决定，身份、状态机、停止与断线边界见[执行身份与生命周期](execution.md)。

## 技术栈

前端使用 React 19、TypeScript、Vite、Tailwind CSS v4（`@tailwindcss/vite`，CSS-first 配置）、Framer Motion、React Router 7（`BrowserRouter`，URL 即 tab 状态）、Zustand 与 TanStack Query 5。后端使用 Node.js 与 Express，通过子进程调用 `maa` CLI，使用 `node-cron` 调度，通过 Telegram Bot API 发送通知；模拟器连接依赖 ADB 与 ScrcpyOverWebRTC。依赖版本以 `package.json` 为准。

## 代码边界

- 前端生产源码按 `app → pages → features → shared` 组织；依赖方向、公开面、状态所有权与生命周期见[前端架构与所有权](frontend.md)，遮挡层与页面视觉规则以根 [DESIGN.md](../../DESIGN.md) 为唯一来源。
- 前端配置、Query、只读请求与跨域失效的契约见[前端数据层](data.md)；领域特有的面板、命令与竞态见[文档索引](../README.md#领域与运行时契约)。
- 后端请求流向为 `routes → controllers → services → utils`，`app.ts` 只做应用装配，`server.ts` 负责传输与启动；分层约束以实现与 `apps/server/scripts/guardrails.ts` 为准，启动、就绪与关闭见[服务端运行时与持久化](backend-runtime.md)。
- 服务端与 MAA CLI、ADB、日志、回调及 Telegram 的边界与失败语义见[后端外部集成](backend-integrations.md)。
- 领域类型归各 `features/<domain>/types/`，不集中到 `shared/types/`。
- `packages/maa-go/` 是独立 Go module，通过 purego 调用 MaaCore 的 C ABI；它不是 Node 包，不进入 pnpm workspace。Go module 由根 `go.work` 串联，用法与部署方式见 [maa-go README](../../packages/maa-go/README.md)，公开契约见其包注释 `doc.go`。

## 验证入口

`pnpm verify` 是两个包 guardrails、lint、stylelint、类型检查与构建的汇总入口；具体命令与适用场景见[开发指南](../development/README.md)和[验证归属](../specs/dev/testing.md#3-验证归属)。静态护栏只证明依赖方向与字面原语，不证明运行时所有权；布局、交互、执行生命周期与真实设备链路需要浏览器或真实链路核对。
