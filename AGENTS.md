# 仓库开发指南

## 环境与常用命令

使用 Node.js 24+ 与 pnpm 12+；依赖只在仓库根目录安装，只保留根 `pnpm-lock.yaml`，不引入子包锁文件。以下命令均在仓库根目录执行。

| 目的 | 命令 |
| --- | --- |
| 安装依赖 | `pnpm install`（复现 CI 时加 `--frozen-lockfile`） |
| 启动前后端 | `pnpm dev`；单独启动 `pnpm dev:client` / `pnpm dev:server` |
| 构建 | `pnpm build`：客户端类型检查、构建与 precache 校验；服务端语法检查 |
| 测试 | `pnpm test`：客户端 Vitest + 服务端 `node:test` |
| 客户端快速回归 | `pnpm verify:fast`：客户端 guardrails、oxlint、类型检查与相对 `origin/main` 的改动测试；不含样式检查、构建与服务端流程 |
| 主要质量检查 | `pnpm verify`：两个包的 guardrails、类型检查、测试与构建，客户端另含 oxlint 与 stylelint |
| 样式检查 | `pnpm --filter la-pluma-next-client stylelint` |
| 生产启动 | `pnpm start` |

## 开发工作流

1. 从 `main` 切主题分支，先定位既有领域、服务与状态所有者，再决定改动落在哪一层。
2. 交付说明写清实际执行过哪些检查、哪些仍未验证。
3. 提 PR，等 CI 门禁通过后合入 `main`；`main` 受分支保护，必须 `verify` 状态。

## 全局约束

- 保持对外标识不变：环境变量、CSS 类名与 localStorage key、HTTP 头、Agent API 标识与 UI 主题存储 key 的既有前缀，重命名不能顺带改这些约定。
- 真实设备链路依赖 `maa` CLI、MaaCore 及资源、ADB；临时复现与浏览器核对不能证明设备侧可用。
- 执行是否完成只由 Run 终态决定：HTTP 返回、子进程 idle、断网或页面卸载都不构成完成信号。

## 子目录指南路由

这些指南只承载所在目录的独立规则，按任务读取，不必预先通读。

| 目录 | 该目录 AGENTS.md 覆盖什么 | 什么任务下需要读它 |
| --- | --- | --- |
| `apps/server/` | 服务端分层与控制器边界、执行与回调、持久化与运行时、类型与依赖护栏 | 修改 `apps/server/` 的 API、执行与调度、设备连接或存储 |
| `apps/web/` | 前端分层与所有权、状态与生命周期、UI/样式/PWA 规则、按改动选择验证 | 修改 `apps/web/` 的页面、领域、共享组件、样式或构建配置 |

## 延伸阅读

每项只在对应任务需要时读取；详细流程与契约以原文为单一事实来源。

| 入口 | 用途与阅读时机 |
| --- | --- |
| [测试规范](docs/specs/dev/testing.md) | 写临时测试、修复 Bug 的留痕要求或判断验证手段前 |
| [代码注释规范](docs/specs/dev/code-comments.md) | 写或评审任何代码注释前；默认零注释，例外与禁止项以原文为准 |
| [Git 规范](docs/specs/dev/git.md) | 拟定 commit message 或创建分支前；提交信息用英文 Conventional Commits |
| [文档编写规则](docs/specs/dev/documentation.md) | 新增或改写仓库文档、判断内容保留与删除 |
| [AGENTS.md 编写规则](docs/specs/dev/agents-md.md) | 编写或更新根与子目录指南、判断内容该放在哪一层 |
| [项目 README](README.md) | 首次安装、启动或准备真实设备联调 |
| [文档索引](docs/README.md) | 按任务定位领域契约、配置、部署与 API 文档 |
| [整体架构](docs/architecture/README.md) | 确认技术栈、目录结构与跨前后端边界 |
| [开发指南](docs/development/README.md) | 查询检查入口、样式治理、文件类型与专项检查细节 |
| [维护说明](docs/development/maintaining.md) | 发布流程、兼容性标识、提交前复核与文档归属规则 |
| [部署指南](docs/guides/deployment.md) | 修改 Docker、HTTPS/PWA、反向代理或子路径部署 |
| [CI 与工作流说明](.github/workflows/README.md) | 调整质量门禁或确认某项检查在 CI 中的触发条件 |
