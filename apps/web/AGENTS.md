# Client 开发指南

本指南拥有 `apps/web/` 的分层与所有权、状态与生命周期、UI/样式/PWA 规则及按改动选择的验证边界；不拥有视觉设计与各领域公开契约。下文 `src/` 路径相对于本目录；命令均从仓库根目录执行。

## 分层与代码组织

客户端使用 React、TypeScript、Vite、Tailwind CSS v4、TanStack Query 和 Zustand。生产代码按 `app → pages → features → shared` 分层，功能域之间可单向协作：

- 页面域只组合工作区，不直接持有业务端点、传输、QueryClient、存储或轮询；`features/<domain>` 以 `index.ts` 为唯一对外入口，自持组件、hooks、模型、API、类型、样式与状态；`shared` 不感知业务域，`shared/api` 不新增业务端点。
- 跨域显式从 `@/features/<domain>` 导入，禁止深路径与跨域相对路径；域内使用相对 import，`model/` 不依赖 `components/`。领域协作须保持无环，`task-execution` 只能依赖自身与 `shared`。
- `src/shared/ui/` 中 shadcn CLI 生成文件随上游原样保留，不适用仓库零注释政策；有意修改必须是明确的语义决策并记录。
- 不把页面逻辑原样搬入 hook 来绕过职责护栏；结构调整后审查实际所有权。
- 新应用代码与脚本使用 TypeScript；组件沿用 PascalCase，hooks 使用 `use` 前缀；纯类型依赖用 `import type` 或内联 `type`。

## 状态、资源与生命周期

- 服务端只读资源由所属域的 Query 定义与 key 持有，使用既有 key 工厂与应用级 QueryClient；页面、Zustand 与跨域不另建同义可写副本。请求把 `signal` 传到实际调用并校验载荷；取消保留 `AbortError`，不展示为请求失败。配置草稿、执行命令、日志与预览会话不作为普通 Query 资源。
- 写成功后由领域所有者刷新自身缓存，并通过 `resource-invalidation` 发布精确作用域；失败不发布成功失效，端口不携带资源数据。Dashboard 必须取得完整有效快照后原子提交，单路失败保留旧快照。
- 自动化、作业、肉鸽与通知配置的草稿、pending 和串行提交归 `user-config` 协调器；页面不另建保存队列。完整提交全部成功后才确认同步，半失败保留草稿和显式重试入口。Run 身份、提交、观察与目标停止归 `task-execution` 控制器；请求返回、断网、进程 idle 或页面清理均不能推断完成，重连和刷新只恢复观察。
- URL 是当前 tab 的唯一来源；已访问页面通过 React `Activity` 保活，隐藏保留状态并清理 Effects，不等于卸载或文档隐藏。页面隐藏只清理订阅、读取和交互副作用，不停止后台任务或应用级执行观察；日志、预览、Query 各按自己的恢复契约处理。
- 删除旧 API、持久化格式或兼容适配前，须确认生产源码、公开导出与支持窗口均无消费者，并覆盖本地持久化升级规则。

## UI、样式与 PWA

- 通用原语从 `@/shared/ui` 复用，手写通用组件归 `@/shared/components`；新增或调整公共组件时同步公开导出、类型与 `src/shared/components/README.md`，不在页面复制已有控件。需要统一弹窗壳层的表单、选择器与设置/发现弹窗使用 `DialogFrame` / `DialogBody` / `DialogFrameFooter`，不复制标题栏、关闭按钮与滚动壳层；无高度上限的简单弹窗可直接组合生成原语。
- 页面根统一使用 `PageShell`，不自建标题或页头；壳层与样式通过 `data-region` / `data-page-*` 定位，不恢复 legacy 页面类或属性。设备画面布局统一使用 `@/features/device-mirror` 的 `DeviceMonitorLayout`（`standard`/`workbench`/`mode`），页面只提供具名区域与布局位置，不新建页面级设备网格或自行渲染 `DeviceMonitorPanel`；共享设备画面样式归 `features/device-mirror`（沿用 `device-monitor-*` / `device-preview-*` 命名），不消费主题玻璃、不以 `data-page-kind` 或样式加载顺序切换。
- 视觉与样式契约以 DESIGN 为单一来源：全局 token、层序与基础壳层归 `src/styles/`，`index.css`、`layout.css`、`chrome.css` 不接收页面选择器；领域样式放 `features/<domain>/styles/` 并由域入口导入 `@layer page`。保持 `theme, base, components, page, utilities` 层序与既有语义 token/Tailwind canonical 类名；默认基线保持实色（弹层遮罩 scrim 的模糊除外），不新增裸 z-index 层、裸视口高度或 arbitrary 断点，局部例外按 DESIGN 的 Viewport Contract 登记。
- 避免不必要的辅助标签与说明，让布局本身解释；Base UI 弹层经 `document.body` portal，PWA 安装/更新提示按应用根作用域核对，样式改动核对弹层、深浅主题与响应式断点。修改分包或 PWA 配置时所有 JS chunk 进入预缓存，新增 chunk 同步 `createWorkboxConfig` 匹配规则，保留导航回退排除与启动主题/静态启动壳行为。

## 按改动选择验证

| 影响范围 | 验证要求 |
| --- | --- |
| 纯逻辑、领域状态与请求 | 无自动化门禁，由类型检查与交付说明中的复现记录支撑。 |
| 竞态、保存、取消、保活或恢复 | 在浏览器中复现迟到结果、失败保旧、隐藏/恢复与跨页协作。 |
| CSS、组件外观、布局或弹层 | 运行 `pnpm --filter la-pluma-next-client stylelint`，并在浏览器中人工核对受影响页面与主题。 |
| 分包、Service Worker、启动壳、base path | 运行客户端构建并检查相应回归；构建已包含预缓存完整性校验，启动壳或首帧变化还需人工核对。 |
| 性能优化 | 使用既有性能采样协议；比较双方保持构建、数据、设备和完成语义一致，不把 DOM mutation 或 CDP 指标当作 React render/commit 次数。 |

- 改动后的快速回路用 `pnpm --filter la-pluma-next-client guardrails && pnpm --filter la-pluma-next-client lint && pnpm --filter la-pluma-next-client type-check`；提交前仍运行 `pnpm --filter la-pluma-next-client verify` 覆盖样式检查与构建。
- README 截图使用匹配已安装 Playwright 版本的 Docker 镜像；截图不可跨环境复用。

## 子目录指南路由

这些指南只承载所在目录的独立规则，按任务读取，不必预先通读。

| 目录 | 该目录 AGENTS.md 覆盖什么 | 什么任务下需要读它 |
| --- | --- | --- |
| `src/features/automation/` | 自动化页面布局、任务流/编辑/计划与通知组件约定、数据边界与禁止项 | 修改自动化页面、任务配置、计划/通知卡片或执行接线时 |
| `src/features/combat/` | 作业页面布局、搜索/详情/队列/作业集组件约定、本地兼容数据与禁止项 | 修改作业页面、搜索预览、队列/作业集或执行接线时 |
| `src/features/settings/` | 配置页布局、区块/卡片/表单行结构与新增卡片约束 | 修改配置页区块、卡片、表单行或页内目录时 |

## 延伸阅读

按任务读取所需契约，不必一次读完。

| 入口 | 用途与阅读时机 |
| --- | --- |
| [前端架构与所有权](../../docs/architecture/frontend.md) | 新增领域、路由、调整状态归属、兼容入口或主题契约时；也作为领域文档的导航。 |
| [开发指南](../../docs/development/README.md) | 查询多 worktree、样式治理、文件类型与截图生成时。 |
| [前端数据层](../../docs/architecture/data.md) | 新增共享资源、配置适配器、Query key、只读请求、写后刷新或跨页一致性修改前，核对所有权、发布与接收范围。 |
| [执行身份与生命周期](../../docs/architecture/execution.md) | 修改执行提交、观察、停止、身份恢复或全局运行展示前。 |
| [设计规范](../../DESIGN.md) | 修改视觉、交互、token、主题与样式层序前；此处是设计规则的单一来源。 |
| [通用组件](src/shared/components/README.md) | 选用或调整公共控件时读取目录约定，组件 API 以源码与类型为准。 |
| [性能采样说明](scripts/browser/performance/README.md) | 性能优化或报告性能结论前，确认采样协议和指标限制。 |
