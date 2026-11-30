# 依赖与职责护栏

客户端 `verify` 的第一步。规则实现在 `apps/web/scripts/guardrails.ts`，CLI 为 `apps/web/scripts/check-guardrails.ts`；它做静态事实判断，不证明运行时所有权，也不替代执行、配置或 Query 的行为契约。

## 检查什么

| 检查 | 不变量 |
| --- | --- |
| 功能域依赖环 | `features/*` 折叠成节点后无强连通分量；允许页面域之间按公开面单向协作，不要求零 import |
| 分层与公开面 | 只允许 `app → pages → features → shared`；跨域只经 `@/features/<domain>` 根入口；同域内部用相对路径；`features` 不依赖 `pages`/`app`，`shared` 不依赖 `features`/`pages`/`app` |
| 模型与组件 | `features/*/model/**` 不依赖同域 `components/**`（含 `import type`）；纯模型与持久化逻辑不依赖 React 组件 |
| 非页面微域 | `features/task-execution` 只依赖自身与 `shared`；`runtime-status` 单向消费它的运行投影 |
| 页面职责 | `pages/*/*` 生产文件不直接持有传输、存储或轮询原语，也不经公开面转发领域 `api/`；页面只组合页面壳、工作区与领域容器/hook |
| 布局壳层锚点 | `Layout`、导航壳与 `PageShell` 的稳定 `data-region`/`data-page-*` 锚点存在 |
| 全局样式作用域 | `styles/index.css`、`layout.css`、`chrome.css` 的选择器 prelude 不含页面/领域选择器 |

页面检查只看页面文件自身；页面调用所属领域的 hook 与容器不受限制。`setTimeout`、`requestAnimationFrame` 与 DOM 事件不计为业务轮询。依赖图按 import 说明符建边，不区分类型导入，这是保守策略：共享类型应放到 `model` 或 `shared`。

`apps/web/.oxlintrc.json` 负责编辑器内的即时反馈（深路径、features/shared 反向依赖），CLI 额外解析相对路径、目录 index 与动态 import，能发现字符串规则看不到的公开面绕过与真实域环。新增边界时先更新脚本，再考虑 oxlint 提示。

## 验证

```bash
pnpm --filter la-pluma-next-client guardrails
```

CI 将它作为客户端检查的独立步骤运行；`pnpm verify` 包含它。

## 已知限制

- 静态分析只证明 import 与字面原语，不证明运行时谁真正写状态；跨 remount 的所有权仍需浏览器核对。
- 页面检查不覆盖 `document.*` 监听、递归 `setTimeout` 轮询、由变量或字符串拼接生成的动态 import。
- 端点检查覆盖 feature index 的直接/`export *`/`export * as`、同文件 `import`/`export` 转发与字面量动态 import；经本地 const 或第二个模块再转发、把命名空间整体传给其他函数、经对象字段或数组转存时可能漏报。别名按文件内同名合并，不做完整作用域解析。
- 未写 `type` 的纯类型导入仍按运行时导入处理；需要跳过时使用 `import type` 或内联 `type`。
- `api/` 的纯辅助导出也会被视为端点；确需在页面直接使用时，应由领域公开面提供非 `api/` 位置的导出或扩展白名单。
- 布局锚点只核对固定文件中的 JSX 属性存在性，不验证唯一、位置、条件渲染或运行时可见性。
- 全局样式只做选择器前缀匹配，不解析完整 CSS：`#automation-*`、`[class*="automation-"]` 与拼接选择器不会被识别；新增页面域时需同步更新领域前缀集合。
