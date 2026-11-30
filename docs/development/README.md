# 开发指南

## 环境

Node.js 24+、pnpm 12+；MAA CLI 已安装，并执行过 `maa install` 安装 MaaCore 与资源。依赖只在仓库根目录安装，只保留根 `pnpm-lock.yaml`。

## 多 worktree 开发

每个 worktree 在自己的仓库根目录安装依赖、运行检查。默认 `pnpm dev` 使用前端 5173、后端 3000；同时启动另一个 worktree 时指定不同端口：

```sh
PORT=3100 LA_PLUMA_DEV_PORT=5273 pnpm dev
```

浏览器打开 `http://localhost:5273`，`/api`、`/game-assets` 与 `/webrtc-signaling` 都代理到该实例的 `http://localhost:3100`。前端端口被占用时启动失败，不自动换端口。

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `PORT` | `3000` | 后端监听端口，也用于推导开发代理目标 |
| `LA_PLUMA_DEV_PORT` | `5173` | Vite 开发服务器端口 |
| `LA_PLUMA_DEV_API_TARGET` | `http://localhost:<PORT>` | 显式指定三路开发代理的后端 HTTP(S) origin，优先于 `PORT` |

变量通过启动命令或 shell `export` 传入；只给客户端配置端口不会启动或修改另一个后端。单独运行前端连接已有后端时，例如 `LA_PLUMA_DEV_PORT=5273 LA_PLUMA_DEV_API_TARGET=http://localhost:3100 pnpm dev:client`。开发变量不会注入浏览器代码；子路径仍使用 `VITE_BASE_PATH` 与 `LA_PLUMA_BASE_PATH`，见[部署指南](../guides/deployment.md#子路径部署)。

应用数据默认位于各 worktree 自己的 `apps/server/data/`，不要把该目录软链为共享可写目录。MAA 配置、资源、ADB 与设备预览可能使用同一套外部运行时；普通 PR 验证不连接真实设备，真实设备联调由一个指定实例执行。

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

README 的“界面预览”由 `apps/web/scripts/browser/screenshots/` 单独生成，只输出浅色主题；复用 `visual/` 的确定性 harness、固定 fixture、固定时间与 Playwright 镜像，不读取本机配置。

```bash
pnpm screenshots:readme
```

- 桌面 1440×900 输出 `screenshots/automation-web-light.png`；移动 440×956 输出 `automation-mobile-light.png`。
- 展示任务流在 `screenshots/fixtures.ts` 覆盖；基础接口复用 `visual/fixtures.ts`。
- 截图展示“无最近执行”的空闲状态；桌面侧栏身份固定为阿米娅，头像用 `screenshots/assets/amiya.png`，不依赖外部图片网络。
- 这是文档资产生成器，不加入 `pnpm verify`，没有 CI 截图门禁；更新后审阅图片差异并随文档提交。

## 文件类型

`apps/web/` 下的应用代码、构建脚本与浏览器工具一律使用 TypeScript。`tsc -b` 通过两个 project 覆盖：`tsconfig.app.json` 检查 `src`，`tsconfig.node.json` 检查 `vite.config.ts` 与 `scripts/**`。Node 侧脚本直接以 `node xxx.ts` 运行（Node 24 原生类型擦除，只使用可擦除语法：不用 `enum`、`namespace` 与构造器参数属性）。

## 检查入口

常用命令以根 `package.json` 与各包 `package.json` 的 scripts 为准；测试边界、验证归属与修 Bug 留痕要求见[测试规范](../specs/dev/testing.md)，分层与页面职责护栏见[依赖与职责护栏](../specs/dev/guardrails.md)。
