# 仓库开发指南

本文件是仓库唯一阅读入口，拥有全局约束、常用命令与导航；不拥有各领域、架构与流程契约。

## 环境与常用命令

使用 Node.js 24+、pnpm 12+ 与 Go 1.26.10+（`packages/maa-go` 保持 `go 1.25.0` 语言下限与 `toolchain go1.26.9` 的独立 module 兼容窗口）；Go 静态分析使用 golangci-lint 2.14.0。依赖只在仓库根目录安装，只保留根 `pnpm-lock.yaml`，不引入子包锁文件。Go 代码按 module 各自持有 `go.mod`、`go.sum`，根 `go.work` 只用于本地串联，不合并依赖文件。以下命令均在仓库根目录执行。

| 目的 | 命令 |
| --- | --- |
| 安装依赖 | `pnpm install`（复现 CI 时加 `--frozen-lockfile`） |
| 启动前后端 | `pnpm dev`；单独启动 `pnpm dev:client` / `pnpm dev:server` |
| 构建 | `pnpm build`：客户端类型检查、构建与 precache 校验，同步 dist 并编译 Go 服务端 |
| 主要质量检查 | `pnpm verify`：客户端 guardrails、lint、stylelint、类型检查、构建与预缓存校验；同步 web dist；Go 格式、golangci-lint、binding/服务端 build 与 vet、archcheck |
| 样式检查 | `pnpm --filter la-pluma-next-client stylelint` |
| 启动服务端 | `pnpm start` |
| Go 静态分析 | `golangci-lint run ./apps/server/... ./packages/maa-go/...`（`pnpm lint:go`） |
| Go 构建与静态检查 | `CGO_ENABLED=0 go build ./packages/maa-go/...`；`CGO_ENABLED=0 go vet ./packages/maa-go/...`；`CGO_ENABLED=0 go build ./apps/server/...`；`CGO_ENABLED=0 go vet ./apps/server/...` |
| Go 护栏与格式 | `go run ./apps/server/cmd/archcheck`；`gofmt -l packages/maa-go apps/server` |

## 开发工作流

1. 从 `main` 切主题分支，先定位既有领域、服务与状态所有者，再决定改动落在哪一层。
2. 交付说明写清实际执行过哪些检查、哪些仍未验证。
3. 提 PR，等 CI 门禁通过后合入 `main`；`main` 受分支保护，必须 `verify` 状态。

## 全局约束

- 保持对外标识不变：环境变量、CSS 类名与 localStorage key、HTTP 头与 UI 主题存储 key 的既有前缀，重命名不能顺带改这些约定。
- 真实设备链路依赖 MaaCore 及资源、ADB；临时复现与浏览器核对不能证明设备侧可用。
- 执行是否完成只由 Run 终态决定：HTTP 返回、子进程 idle、断网或页面卸载都不构成完成信号。

## 子目录指南路由

这些指南只承载所在目录的独立规则，按任务读取，不必预先通读。

| 目录 | 该目录 AGENTS.md 覆盖什么 | 什么任务下需要读它 |
| --- | --- | --- |
| `apps/server/` | Go 服务端分层与所有权、CorePort/适配器边界、持久化与 HTTP 实现约束、验证入口 | 修改 `apps/server/` 的服务端装配、API、执行、迁移或存储 |
| `apps/web/` | 前端分层与所有权、状态与生命周期、UI/样式/PWA 规则、按改动选择验证 | 修改 `apps/web/` 的页面、领域、共享组件、样式或构建配置 |
| `packages/maa-go/` | 分层所有权、MaaCore C ABI 声明与符号策略、并发不变量 | 修改 Go 绑定、native 层或绑定文档 |

## 延伸阅读

每项只在对应任务需要时读取；详细流程与契约以原文为单一事实来源。

| 入口 | 用途与阅读时机 |
| --- | --- |
| [测试规范](docs/specs/dev/testing.md) | 写临时测试、维护浏览器截图/性能产物生成工具、修复 Bug 的留痕要求或判断验证手段前 |
| [代码注释规范](docs/specs/dev/code-comments.md) | 写或评审任何代码注释前；默认零注释，例外与禁止项以原文为准 |
| [Git 规范](docs/specs/dev/git.md) | 拟定 commit message 或创建分支前；提交信息用英文 Conventional Commits |
| [文档与 AGENTS 编写规则](docs/specs/dev/documentation.md) | 新增或改写文档、判断内容保留与删除、编写或更新根/子目录 AGENTS.md 前 |
| [项目 README](README.md) | 首次安装、启动或准备真实设备联调 |
| [文档索引](docs/README.md) | 按任务定位领域契约、配置、部署与 API 文档 |
| [整体架构](docs/architecture/README.md) | 确认技术栈、代码边界与跨前后端边界 |
| [开发指南](docs/development/README.md) | 查询多 worktree、样式治理、文件类型与截图生成 |
| [维护说明](docs/development/maintaining.md) | 分支、发布流程、镜像与兼容性标识 |
| [部署指南](docs/guides/deployment.md) | 修改 Docker、HTTPS/PWA、反向代理或子路径部署 |
| [CI 与工作流说明](.github/workflows/README.md) | 调整质量门禁或确认某项检查在 CI 中的触发条件 |
