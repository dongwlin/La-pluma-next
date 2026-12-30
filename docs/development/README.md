# 开发指南

本文件拥有多 worktree 开发、样式治理、文件类型与检查入口约定；不拥有设计规则、领域契约与发布流程。

## 环境

Node.js 24+、pnpm 12+、Go 1.26.10+（`packages/maa-go` 保持 `go 1.25.0` 语言下限与 `toolchain go1.26.9` 的独立 module 兼容窗口），Go 静态分析使用 golangci-lint 2.14.0（`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0`）；本地构建与浏览器检查不要求 MaaCore，真实任务联调需要 MaaCore 动态库、游戏资源与 ADB。依赖只在仓库根目录安装，只保留根 `pnpm-lock.yaml`；Go 依赖按 module 保存在 `apps/server/go.mod`、`packages/maa-go/go.mod`，根 `go.work` 只做本地串联。

## 多 worktree 开发

每个 worktree 在自己的仓库根目录安装依赖、运行检查。默认 `pnpm dev` 同时启动 Go 服务端（`scripts/dev.mjs` 临时编译并运行 `./apps/server/cmd/server`，默认端口 3000）与 Vite 前端（5173）；`scripts/dev.mjs` 把默认 `LA_PLUMA_DATA_DIR` 设为当前 worktree 的 `apps/server/data`。`pnpm dev` 与 `pnpm dev:server` 启动前会从 `50000`（或 `LA_PLUMA_PREVIEW_UDP_PORT` 指定值）开始探测空闲 UDP 端口，被占用时依次递增，选中的端口打印到终端并传给服务端。同时启动另一个 worktree 时指定不同端口：

```sh
PORT=3100 LA_PLUMA_DEV_PORT=5273 pnpm dev
```

浏览器打开 `http://localhost:5273`，`/api` 与 `/game-assets` 都代理到该实例的 `http://localhost:3100`。前端端口被占用时启动失败，不自动换端口。实时预览的媒体候选地址取自代理发往服务端的 Host，本机开发默认解析为 IPv4 回环地址；媒体 UDP 端口由开发脚本自动选择空闲端口，因此本机运行默认 Compose 容器占用 UDP `50000` 时会自动改用后续端口。

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `PORT` | `3000` | Go 服务端端口，也用于推导开发代理目标 |
| `LA_PLUMA_DEV_PORT` | `5173` | Vite 开发服务器端口 |
| `LA_PLUMA_DEV_API_TARGET` | `http://localhost:<PORT>` | 显式指定开发代理的后端 HTTP(S) origin，优先于 `PORT` |
| `LA_PLUMA_DATA_DIR` | `apps/server/data`（仅 `pnpm dev` 脚本） | 开发运行数据目录；生产二进制默认相对 cwd 的 `data/` |
| `LA_PLUMA_PREVIEW_UDP_PORT` | `50000`（仅 `pnpm dev` / `pnpm dev:server` 的探测起点） | 实时预览媒体 UDP 端口起点；被占用时自动递增，选中的端口传给服务端；生产二进制与 Docker 默认固定使用 `50000` |
| `LA_PLUMA_CORE_DIR` | 空，回退 `MAA_DATA_DIR`（按平台默认解析） | MaaCore 动态库目录 |
| `LA_PLUMA_RESOURCE_DIR` | 空，跟随 Core 目录 | MaaCore 资源目录 |

开发变量不会注入浏览器代码；子路径仍使用 `VITE_BASE_PATH` 与 `LA_PLUMA_BASE_PATH`，见[部署指南](../guides/deployment.md#子路径部署)。应用数据默认位于各 worktree 自己的目录，不要把 `data` 软链为共享可写目录。MAA 配置、资源、ADB 与设备预览可能使用同一套外部运行时；普通 PR 验证不连接真实设备，真实设备联调由一个指定实例执行。

## 样式治理

### 全局样式冻结

`apps/web/src/styles/index.css`、`layout.css` 与 `chrome.css` 已完成分层，不再接受页面级选择器：页面样式由各功能域自持，写在 `features/<domain>/styles/<domain>.css` 并由该域 `index.ts` 导入，统一收进 `@layer page`；新样式按组件目录或功能域目录新增。完整规则见 [DESIGN.md](../../DESIGN.md) 的“层序与 token 单源”“档位即规范”两节。

浏览器下限：Tailwind v4 依赖原生 cascade layers、`color-mix()`、OKLCH 与 `@property`，前端最低支持 **Safari 16.4+ / Chrome 111+ / Firefox 128+**；低于该下限不保证样式正确。

PWA 预缓存：新增 JS chunk 时必须同步 `createWorkboxConfig` 的 `globPatterns`，否则构建的 `check-precache` 会失败。

视口断点与方向以 [DESIGN.md](../../DESIGN.md#breakpoints) 的 Breakpoints 表为准：CSS 使用 `width < Npx` / `width >= Npx` 区间语法，JS 媒体查询用 `apps/web/src/shared/lib/breakpoints.ts` 的 `BREAKPOINTS` 生成，不新增未登记阈值。

视口高度契约以 [DESIGN.md](../../DESIGN.md#viewport-contract) 为准：壳层与启动壳的 dvh → lvh → vh 分支、弹层高度 token、日志控制台这类页内固定块的 `svh` + `vh` 兜底，以及 `chrome.css` more-sheet 与 `ScrcpyDeviceView` 沉浸层两个局部例外。该契约没有自动检查，修改视口单位或弹层高度前先核对 DESIGN，并在浏览器中核对受影响页面与断点。

### stylelint

样式规则全部为 error 级别，任何违规都让 `stylelint` 非零退出，不存在容忍基线：

```bash
pnpm --filter la-pluma-next-client stylelint
```

`pnpm verify` 包含样式检查；CI 将客户端检查、客户端构建与服务端检查拆成并行任务，`stylelint` 归客户端检查。

### README 界面截图

README 的“界面预览”由 `apps/web/scripts/browser/screenshots/` 单独生成，只输出浅色主题；复用 `visual/` 的确定性 harness、固定 fixture、固定时间与 Playwright 镜像，不读取本机配置。mock 端点需与当前 Go API 保持同步，使用前先核对；当前 `pnpm screenshots:readme` 入口保留。

- 桌面 1440×900 输出 `screenshots/automation-web-light.png`；移动 440×956 输出 `automation-mobile-light.png`。
- 截图展示“无最近执行”的空闲状态；桌面侧栏身份固定为阿米娅，头像用 `apps/web/scripts/browser/screenshots/assets/amiya.png`，不依赖外部图片网络。
- 这是文档资产生成器，不加入 `pnpm verify`，没有 CI 截图门禁；更新后审阅图片差异并随文档提交。

## 文件类型

`apps/web/` 下的应用代码、构建脚本与浏览器工具一律使用 TypeScript。`tsc -b` 通过两个 project 覆盖：`tsconfig.app.json` 检查 `src`，`tsconfig.node.json` 检查 `vite.config.ts` 与 `scripts/**`。Node 侧脚本直接以 `node xxx.ts` 运行（Node 24 原生类型擦除，只使用可擦除语法：不用 `enum`、`namespace` 与构造器参数属性）。

Go 服务端通过 `go run ./apps/server/cmd/archcheck` 校验分层、依赖方向与单文件大小提示；前端构建产物通过 `node scripts/prepare-web-dist.mjs` 同步到 `apps/server/internal/httpapi/web/dist` 供 `go:embed` 内嵌，不需要提交构建产物（仅 `.keep` 入库）。

## 检查入口

常用命令以根 `package.json` 的 scripts 为准：

| 命令 | 内容 |
| --- | --- |
| `pnpm build` | 客户端 `tsc -b`、Vite 构建、预缓存校验，同步 dist，并编译 Go 服务端 |
| `pnpm verify` | 客户端 guardrails/lint/stylelint/type-check/build/precache + Go `gofmt` 检查、golangci-lint 静态分析、binding 与服务端 build/vet、`archcheck` |
| `pnpm lint:go` | 仅运行 Go 静态分析（staticcheck/unused/unparam） |
| `pnpm dev` / `pnpm dev:client` / `pnpm dev:server` | 同时或分别启动开发进程 |
| `pnpm start` | 以当前嵌入产物启动 Go 服务端（需先构建） |

测试边界、验证归属与修 Bug 留痕要求见[测试规范](../specs/dev/testing.md)；不提交 `_test.go` 与临时验证脚本，临时测试写入不进入版本控制的路径、用完即删，结论记录在交付说明。
