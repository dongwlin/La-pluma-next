---
name: La Pluma Next
description: 面向《明日方舟》自动化的本地 Web 控制台，使用固定工作台结构、默认主题语义 token 与共享布局 token。
colors:
  bg: "#f2f2f7"
  bg-soft: "#e5e5ea"
  surface-solid: "#ffffff"
  surface-muted: "rgba(118, 118, 128, 0.12)"
  border: "rgba(60, 60, 67, 0.18)"
  border-strong: "rgba(60, 60, 67, 0.28)"
  text: "#1c1c1e"
  text-muted: "#636366"
  text-soft: "#8e8e93"
  accent: "#007aff"
  accent-strong: "#005ecb"
  accent-action: "#0066cc"
  accent-action-pressed: "#0055b3"
  accent-soft: "rgba(0, 122, 255, 0.12)"
  success: "#34c759"
  success-text: "#1f7a36"
  success-action: "#248a3d"
  warning: "#ff9500"
  warning-text: "#8a4b00"
  danger: "#ff3b30"
  danger-text: "#c40012"
  danger-action: "#d70015"
  info: "#5856d6"
  dark-bg: "#000000"
  dark-bg-soft: "#2c2c2e"
  dark-surface: "#1c1c1e"
  dark-surface-muted: "rgba(118, 118, 128, 0.24)"
  dark-border: "rgba(235, 235, 245, 0.18)"
  dark-border-strong: "rgba(235, 235, 245, 0.28)"
  dark-text: "#f2f2f7"
  dark-text-muted: "#aeaeb2"
  dark-text-soft: "#8e8e93"
  dark-accent: "#0a84ff"
  dark-accent-strong: "#64b5ff"
  dark-accent-soft: "rgba(10, 132, 255, 0.2)"
  dark-success: "#30d158"
  dark-success-action: "#1f7a36"
  dark-warning: "#ff9f0a"
  dark-warning-text: "#ff9f0a"
  dark-danger: "#ff453a"
  dark-danger-text: "#ff453a"
  dark-danger-action: "#ff453a"
  dark-info: "#5e5ce6"
typography:
  page-title:
    fontFamily: &font-app '-apple-system, BlinkMacSystemFont, "SF Pro Text", "SF UI Text", system-ui, sans-serif'
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.35
  section-title:
    fontFamily: *font-app
    fontSize: "1.125rem"
    fontWeight: 600
    lineHeight: 1.45
  card-title:
    fontFamily: *font-app
    fontSize: "1rem"
    fontWeight: 600
    lineHeight: 1.4
  body:
    fontFamily: *font-app
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.5
  caption:
    fontFamily: *font-app
    fontSize: "0.75rem"
    fontWeight: 400
    lineHeight: 1.5
  meta:
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace'
    fontSize: "0.6875rem"
    fontWeight: 500
    lineHeight: 1.4
rounded:
  xs: "6px"
  sm: "8px"
  md: "10px"
  lg: "12px"
  xl: "16px"
  pill: "9999px"
spacing:
  "1": "4px"
  "2": "8px"
  "3": "12px"
  "4": "16px"
  "5": "20px"
  "6": "24px"
  card: "14px"
  section: "18px"
  page: "20px"
  panel: "16px"
  control-x: "16px"
components:
  button-primary:
    backgroundColor: "{colors.accent}"
    textColor: "#ffffff"
    rounded: "{rounded.lg}"
    padding: "0 10px"
    height: "32px"
  button-secondary:
    backgroundColor: "{colors.bg-soft}"
    textColor: "{colors.text}"
    rounded: "{rounded.lg}"
    padding: "0 10px"
    height: "32px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.text}"
    rounded: "{rounded.lg}"
    padding: "0 10px"
    height: "32px"
  input:
    backgroundColor: "transparent"
    textColor: "{colors.text}"
    rounded: "{rounded.lg}"
    padding: "4px 10px"
    height: "32px"
  card:
    backgroundColor: "{colors.surface-solid}"
    textColor: "{colors.text}"
    rounded: "{rounded.xl}"
    padding: "16px"
  nav-active:
    backgroundColor: "{colors.surface-muted}"
    textColor: "{colors.text}"
    rounded: "{rounded.md}"
    padding: "0 12px"
    height: "40px"
---

# Design System: La Pluma Next

## Overview

**Creative North Star: "The Precision Workbench"**

La Pluma Next 是一个高密度的本地自动化控制台，不是营销页面。它的界面首先是一张工作台：固定侧栏负责工作区导航，中央区域承载任务编排、日志、数据和设备预览，移动端则退化为悬浮胶囊导航。所有控件都应当像加工过的系统控件：尺寸精确、反馈短促、层级清楚，不靠装饰制造存在感。

浅色主题读起来像冷调纸面与分层表面，深色主题则是近黑石墨与同一支蓝色信号。密度是刻意保留的：信息可以很满，但层级必须由字重、1px 发丝线和间距 token 建立，而不是由彩色卡片、渐变或投影堆出来。强调色是稀缺资源，只出现在当前导航项、主操作、焦点和运行中的状态上。

**Key Characteristics:**
- 原生语义优先：`Button`、`Input`、`Select`、`Checkbox`、`Switch`、`Progress`、`Badge`、`Alert`、`Card`、`Dialog`、`AlertDialog`、`Sheet` 使用 `shared/ui` 的 shadcn 生成物，`ConfirmAlertDialog`、`Loading` 等应用组件位于 `shared/components`；两者都使用真实语义元素，浏览器、jsdom、SSR 和嵌入式场景渲染一致。
- 单强调色：品牌蓝承担主操作、焦点和选中态；状态色只表达成功、警告、危险和信息。
- 分层而不炫技：普通内容面保持平整，只有 chrome、弹层和可点击卡片使用抬升或 hover 阴影。
- 4px 节奏：布局间距使用 Tailwind 原生档位与组件类；圆角使用 `--radius` 派生档位。
- 移动优先：断点从内容需要出发，不复制桌面布局，也不建立第二套导航状态。

### Source of Truth

- `apps/web/src/styles/index.css`：语义 token 的**唯一来源**（base 层）、Tailwind 入口、`@theme` 圆角派生与 `@theme inline` 颜色映射、通用组件类与跨域 keyframes；页面样式由各功能域自持。
- `apps/web/src/styles/layout.css`：结构几何与 `--layout-*` token（视口、navbar 与安全区高度、侧栏、内容宽度与留白、内容 sticky 顶部偏移、tabbar 安全区与浮动内容底部偏移）；应用 chrome 的尺寸、定位、网格、滚动宿主与 skip link 可访问性样式都在这里，不承载页面级颜色、材质或控件外观。
- `apps/web/src/styles/chrome.css`：只保留默认主题的应用 chrome 视觉样式（导航、tabbar、more-sheet、PWA 入口的实色表面、发丝线、跨域 page-kind 的表面规则与移动端布局覆盖），不定义 token、不使用 `backdrop-filter`。
- `apps/web/src/shared/components`：`PageShell`、`ConfirmAlertDialog`、`EmptyState`、`Loading` 等应用级通用组件；`Button`、`Input`、`Select`、`Checkbox`、`Switch`、`Progress`、`Badge`、`Alert`、`Card`、`Dialog`、`AlertDialog`、`Sheet` 等 shadcn 生成物位于 `apps/web/src/shared/ui`（sidebar 也在该目录）。

本文件描述规则与用途；语义 token 的具体数值以 `apps/web/src/styles/index.css` 为准（frontmatter `colors` 是其镜像，正文不复述数值），布局与结构几何 token 以 `apps/web/src/styles/layout.css` 为准，应用 chrome 的视觉规则以 `apps/web/src/styles/chrome.css` 为准。调整 token 时同步更新 frontmatter。

## 层序与 token 单源

`apps/web/src/styles/index.css` 首行先声明完整层序，再导入 Tailwind：

```css
@layer theme, base, components, page, utilities;
@import "tailwindcss";
```

- **utilities 永远赢**：`page` 位于 `components` 之后、`utilities` 之前；页面 CSS 可以覆盖 base/preflight 与 components，但普通声明不再压过 utilities。确实需要压过 utilities 的页面/组件规则使用 `!important` 并在原位注释原因。
- **page 层**：每个功能域自持自己的页面样式，放在 `features/<domain>/styles/<domain>.css`，由该域 `index.ts` 导入一次，全部位于 `@layer page`；automation 的 `[data-page-kind="automation"]` 样式与共享设备画面（surface、扁平控件）样式分别归 `features/automation` 与 `features/device-mirror` 自持，后者不以页面 kind 切换；通用组件类留在 `@layer components`。
- **域内 CSS 按普通 CSS 处理**：功能域样式文件不经过 Tailwind 入口的编译与降级流水线，不要在其中使用 `@apply`/`@theme` 等 Tailwind 指令；需要厂商前缀的能力按现有写法显式补齐（如 `-webkit-user-select`），浏览器下限仍以 v4 目标为准。
- **token 单源**：语义 token（颜色、圆角、间距、字号、控件高度等）只在 `index.css` 的 `:root` / `html.dark, #app-root.dark` / 媒体查询中定义一次；结构布局 token（`--layout-*`）只由 `layout.css` 定义。浅色、深色与 `prefers-contrast` 的最终生效值都写在这里；`chrome.css` 不再出现同名重定义。
- **深色切换**：主题仍同时给 `html` 与 `#app-root` 加 `.dark`；`html.dark` 与 `#app-root.dark` 都保留为有效选择器。
- **冻结入口**：`index.css`、`layout.css` 与 `chrome.css` 是全局样式的冻结入口，不接收新增页面级选择器；页面样式按上一条归属功能域目录。拦截机制：stylelint 规则全部为 error 级别，违规即失败，用法见 [开发文档](docs/development/README.md) 的「样式治理」一节。

### 层序（z-index scale）

`layout.css` 的 `:root` 定义八个有限层序 token；组件与页面只引用 token，不新增裸 z-index 层：

| token | 值 | 用途 |
| --- | --- | --- |
| `--layout-z-content` | 0 | 页面内容基础层 |
| `--layout-z-sticky` | 10 | 页面内 sticky 元素 |
| `--layout-z-chrome` | 20 | 应用壳 navbar 与顶栏区域内元素 |
| `--layout-z-tabbar` | 30 | 移动端浮动 tabbar |
| `--layout-z-raised` | 40 | 高于 chrome 的应用自绘浮层，如 skip link 与 PWA 提示 |
| `--layout-z-portal` | 50 | Base UI portal 弹层：select、tooltip、dropdown、dialog、sheet 与应用抽屉 |
| `--layout-z-toast` | 60 | sonner toast |
| `--layout-z-immersive` | 70 | 设备沉浸预览 |

`.la-pluma-page` 以 `isolation: isolate` 自成 stacking context，页面内 navbar/tabbar 的 z-index 只在该上下文内比较；Base UI 弹层经 portal 挂在 `document.body` 根并使用 portal token，因此总是高于页面内 chrome。应用代码使用 Tailwind v4 变量简写 `z-(--layout-z-*)`；`shared/ui` 生成物中的 `z-50` 即 portal 层字面量，不由应用层再覆盖。

页面内的局部层仍可保留小数值（如 `z-index: 0/1/2`）。automation 任务选择器是非模态 DropdownMenu，combat 关卡面板是非模态 Popover；两者都随 Base UI portal 挂在 `document.body`，层序使用 `--layout-z-portal`，不设页面局部高位。非模态表示不锁页面滚动、不遮断菜单或弹层之外的交互；automation 任务选择器使用 Base UI 标准的 outside-press、Escape 与焦点归还。

## 档位即规范（Tailwind 原生尺度）

应用直接使用 Tailwind v4 原生档位，不做压缩映射或定向重映射。

- **圆角**：由 `index.css` 的 `--radius: 0.75rem` 经标准派生得到常用四档——`rounded-sm` = `calc(var(--radius) - 4px)`（8px）、`rounded-md` = `- 2px`（10px）、`rounded-lg` = `var(--radius)`（12px）、`rounded-xl` = `+ 4px`（16px）；更大档位不在使用范围，上限为 `rounded-xl`，胶囊用 `rounded-full`。
- **间距**：沿用 v4 动态 spacing 尺度的 .5 步进，卡片内紧密间距用 `gap-3.5`（14px），区块间距用 `gap-4.5`（18px）；`p-*` / `m-*` 与 gap 共用同一 4px 基线节奏。
- **content 检测**：由 Tailwind v4 自动检测 `index.html` 与 `src/**` 取代原 `content` glob，无需额外配置。

## Colors

整体调色板在冷灰纸面上保持克制：一支品牌蓝强调色，一组石墨中性色，以及只用于状态反馈的语义色。各 token 的数值见 frontmatter `colors`。

### Primary
- **Brand Blue**（`accent` / `--primary`）：当前导航项、主操作、链接、焦点环、选中控件和运行中状态。按钮主操作使用 shadcn `bg-primary`（hover 为 `bg-primary/80`）；`.brand-action` 实心表面（`accent-action`）用于分段控件等应用自绘表面，弱背景使用 `--primary-soft`。
- **Blue Signal Rule**：蓝色只承担“当前 / 主要 / 可交互”的信号，不用于装饰性标题、图标底色或大面积背景。

### Secondary
- **Status Green**（`success`）：成功、完成、已连接。
- **Status Amber**（`warning`）：警告、需要确认的中间态；文字使用 `--warning-text`，背景与边框仍使用 `--warning`。
- **Status Red**（`danger` / `--destructive`）：错误、危险操作、不可逆动作；文字使用 `--destructive-text`，背景与边框仍使用 `--destructive`。
- **Status Indigo**（`info`）：信息、提示和中性强调。

游戏资源稀有度是唯一允许的领域色例外，但应封装在资源组件内部，不能扩散成页面主题。

### Neutral
- **Paper White**（`surface-solid` / `bg`）：浅色卡片、页面和 chrome 的基准面。
- **Mist Gray**（`bg-soft` / `surface-muted`）：分组背景、弱容器、未选中控件和列表底。
- **Graphite Ink**（`text` / `text-muted` / `text-soft`）：依次为主文字、次文字、辅助文字。
- **Midnight Graphite**（`dark-bg` / `dark-surface`）：深色主题页面与卡片基底，不使用纯黑大面积铺满内容。
- **Hairline**（`border`）：普通边框和分隔线；需要更明确分隔时使用 `border-strong`。

### Named Rules
**The One Accent Rule.** 品牌蓝是唯一的强调色。任一屏幕中，实心蓝色面积应保持克制；如果所有按钮、图标和标题都在抢蓝色，先删掉装饰性的那些。

**The Semantic Surface Rule.** 页面通过 `Card` 语义 token、`surface-panel`、`surface-soft`、`control-surface`、`control-active`、`brand-action`、`brand-text`、`status-*`、`form-error-*` 使用颜色，不直接写 `from-violet-*`、`text-orange-*`、`bg-cyan-*` 这类页面级色板。

**The Dark Mirror Rule.** 深色主题不是浅色的机械反转：页面变为近黑石墨，文字变为暖白，蓝色略微提亮，但语义关系和强调色的稀缺性保持不变。不要在页面里另建一套深色 token。

## Typography

**Font:** 全站共用一套跨平台系统字体栈（`--font-app`，数值见 frontmatter 与 `index.css`）；中文与拉丁字符共用，不额外引入展示字体。
**Label/Mono Font:** `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace`，只用于编号、时间戳、ID、日志和代码。

**Character:** 字体是“系统原生”的一部分，不表演个性。层级靠字号、字重和颜色（primary / secondary / tertiary）建立；中文标题和正文不增加字距，只有英文全大写微标签可以使用更宽字距。

### Hierarchy
- **Page title / chrome 页面标题** (600, `1.5rem` / `1.35`)：顶栏唯一的 `h1`，直接使用当前工作区名称；桌面与移动端同字号，`document.title` 使用同一来源，页面内不再重复页头。
- **Headline / 区块标题** (600, `1.125rem` / `1.45`)：卡片外的页面区块标题（如设置页的 `h2`）与主要内容区标题。
- **Title / 卡片标题** (600, `1rem` / `1.4`)：紧凑区块、列表分组和卡片内标题；设置页的卡片不再重复区块标题。
- **Subsection / 卡片子区块** (500, `0.875rem` / `1.5`)：卡片内 `h3` 子区块与设置行标签使用同一字重，靠语义与位置区分，不额外加粗。
- **Body / 正文与表单标签** (400–500, `0.875rem` / `1.5`)：描述、输入标签、普通按钮；多行正文使用 `leading-6` 或 `1.6`。
- **Caption / 辅助说明** (400, `0.75rem` / `1.5`)：元数据、提示、筛选标签。
- **Meta / 微标签** (500, `0.6875rem` / `1.4`)：序号、时间戳、短 ID；`11px` 是正文类文字的下限。

### Named Rules
**The Four-Weight Rule.** 只使用 `400`、`500`、`600`、`700`。不要使用依赖系统字体插值的 `650`、`750`、`780`；需要更强层级时先检查字号和颜色，而不是继续加粗。

**The No-Tracking Rule.** 中文标题、正文和按钮不新增 letter spacing；只有英文全大写微标签可以使用更宽字距。

**The 11px Floor Rule.** `8px` 至 `10px` 不得承载中文正文、操作名或重要状态；`11px` 仅用于序号、时间戳和短元数据。

**The Row Label Rule.** 设置行统一单行：标签在左、控件在右；标签使用 `text-sm font-medium text-foreground`。卡片内 `h3` 子区块沿用同一字号与字重。不要标签在上、控件在下，也不要在不同卡片混用 muted、foreground 或额外加粗的标签。

## Layout

布局模型是“固定工作台 + 弹性内容区”。横向宽度与留白只由布局 token 控制，`.la-pluma-content` 与 `.la-pluma-navbar-inner` 共用同一份最大宽度、居中与左右 padding；页面内部不再嵌套同用途的 `max-w-*` 或水平 padding。

页面根统一由 `shared/components` 的 `PageShell` 提供：根节点输出 `data-region="page"` 与 `data-page-kind`，工作台页追加 `data-page-layout="workspace"`，无边框卡片页追加 `data-page-surface="borderless"`；`PageShell` 内部固定一个 `app-stack-section`，页面只提供内容，不自建标题或页头。布局、视觉与浏览器测试通过 `data-region` / `data-page-*` 定位，不依赖实现类名。

- 应用壳的稳定 region 锚点：`page`、`page-header`、`page-title`、`page-content`、`scroll`、`monitor`、`toolbar`、`navbar`、`sidebar`、`tabbar`；滚动宿主固定为 `[data-region="scroll"]`。
- 工作区设备画面布局由 `DeviceMonitorLayout` 输出 `data-device-monitor-layout` 与 `data-monitor-area` 区域锚点；画面样式归 device-mirror 域自持（见「层序与 token 单源」），工具栏使用 shared `Button` / `Tooltip`；`data-region="monitor"` 只由 `DeviceMonitorPanel` 卡片输出，每页恰好一个。
- 内容最大宽度 `112rem`（`--layout-content-max`），两侧对称居中。
- 页面左右留白由 `--layout-page-gutter` 提供：桌面（`1024px` 及以上）`32px`；平板（`640px` 及以上且小于 `1024px`）`20px`；移动（小于 `640px`）`14px`。安全区取 `max(gutter, env(safe-area-inset-*))`，不叠加第二份 inset。
- 基础节奏为 4px。页面外层用 `app-page`，区块之间用 `app-stack-section` / `app-grid-section`，卡片内部用 `app-stack-card` / `app-grid-card`。
- 卡片内边距 `16px`；卡片内部紧密间距 `14px`（`gap-3.5`）；区块间距 `18px`（`gap-4.5`）；页面外层 `20px`，移动端 `14px`。不要用大量 `space-y-6`、`gap-6`、`p-6` 手写版式基准。
- 常规信息卡片使用 `repeat(2, minmax(0, 1fr))`；主次栏建议保持约 `1.1–1.75 : 0.9–1`，工具/筛选窄栏最小约 `16rem`。每一列都要有 `minmax(0, ...)` 或 `min-w-0`，避免长文本横向溢出。
- 阅读型长文本在自己的内容区单独限制行宽；不要把整页内容压成一条窄栏，也不要在内容容器内重复收窄整页宽度。
- 页内目录用于长表单页（当前为设置页）：`xl` 及以上在右侧使用 sticky 目录，小于 `xl` 隐藏；目录不设可见标题、图标、描述或胶囊底，当前项使用 2px 主色左引导线与 foreground 文字，其余为 muted。高亮由滚动位置驱动，跳转复用 `--layout-content-sticky-top` 偏移。带页内目录的页面允许在内容区使用局部宽度上限，确保表单行与目录不被拉满；普通工作台页仍不嵌套同用途的 `max-w-*`。设置页的页面专属几何归本节：根容器居中、局部最大宽度 `72rem`（`max-w-6xl`），`xl` 及以上为内容列 `minmax(0, 1fr)` 加 `13rem` 目录列的 sticky 双列（列间 `2.5rem`），内容列自身区块纵向间距 `2.5rem`；小于 `xl` 单列并隐藏目录，具体类名与数值以页面实现的布局规则为准。

### Responsive Shell

应用使用原生 `.la-pluma-app` 根节点。Navbar、侧栏、页面区域、移动 tabbar 和 Sheet 等 chrome 与交互统一由 `Layout` 及 `shared/components` 通用组件提供；`styles/layout.css` 提供主题无关的布局几何与安全区 token，`styles/chrome.css` 提供默认主题下的应用 chrome 视觉（实色表面、发丝线与移动端布局），不要在页面中另起一套导航或 modal 基础样式。

- 桌面端（`1024px` 及以上）显示 `17rem` 左侧工作台侧栏，移动端隐藏侧栏与品牌并启用底部胶囊导航；侧栏与 tabbar 的结构、导航项视觉与「更多」入口见 Components · Navigation。
- 顶栏固定为两列：页面标题在左（唯一 `h1`，来自当前工作区名称并可截断），操作区在右。页面不再渲染自己的标题、副标题或页头操作区。
- 页面内提供 skip links：`跳到主要内容` 指向 `#main-content`；`跳到主导航` 在桌面（`1024px` 及以上）指向侧栏 `#app-sidebar-navigation`，在移动/平板指向 tabbar `#app-tabbar-navigation`。链接默认移出视口，`:focus` 时固定显示在左上角并避开安全区；未聚焦时不占布局，不可用的那一个在对应断点 `display: none`，不进入焦点顺序。
- 路由 pathname 变化后，焦点移到 `<main id="main-content" tabIndex="-1">`，并通过常驻的 `#page-announcement`（`role="status"`、`aria-live="polite"`、`aria-atomic="true"`）播报 `已切换到<页面名>`。首次挂载不聚焦、不播报；启动期 URL 归一化（replace）同样不触发。当前焦点位于 `role="dialog"` / `role="alertdialog"` 内时不抢焦点。`document.title` 继续使用同一页面标题源。
- 移动 tabbar 的 `<footer>` 保持在 `<main>` 之后，以维持 landmark 与阅读顺序；不要为了 DOM 顺序把 footer 移到 main 之前，直达导航由 `跳到主导航` skip link 提供。
- 明暗与主题由 `ThemeProvider` / `lpn-ui` 管理：顶栏 `ThemeToggle` 只切换 `light`、`dark`、`system`；主题（`themeId`）由设置页「外观」卡片切换。两者都同步到文档根节点和 `.la-pluma-app`。组件或页面不要直接操作 `.dark`，也不要创建局部主题开关。
- `apps/web/index.html` 使用 `viewport-fit=cover`。`Layout` 通过统一 token 管理 navbar、移动 tabbar 和对应安全区高度；自定义 fixed/sticky 层只有在不属于这些 chrome 时才使用 `env(safe-area-inset-*)`，内容区不要重复叠加顶部或底部 inset。
- `--layout-navbar-safe-height` 等于 navbar 高度加顶部安全区，是 navbar 最小高度、内容顶部留白与滚动遮罩的共同来源；页面样式不要手写 navbar 高度或重新拼接 `env(safe-area-inset-top)`。
- 两端壳层的 navbar 都覆盖在滚动宿主之上：滚动宿主占满视口高度，顶栏只保留标题与操作区，正文从 navbar 与安全区之下开始并可从顶栏后方滚过；桌面不为顶栏单独保留网格行。
- 内容 sticky 顶部偏移统一使用 `--layout-content-sticky-top`，取 `calc(var(--layout-navbar-safe-height) + 1rem)`；sticky 内容从 navbar 与安全区之下开始，移动壳层还保持在 tabbar 预留区域之上，不进入尾部渐隐遮罩。
- 页面边缘留白统一由 `Layout` 的 `.la-pluma-content` 提供，内部 `.app-page` 不重复增加上下内边距。桌面底部使用 `0.75rem`（12px）；移动端由外层预留底部导航、安全区和页面间距。
- 浮动内容的底部偏移统一使用 `--layout-floating-bottom-offset`：它等于 `--layout-tabbar-reserved-height`（已包含一次底部安全区）加 `1rem`。移动/平板壳层（小于 `1024px`）的 toast、PWA 安装提示、安装入口与更新条直接消费该 token，不再另加 `env(safe-area-inset-bottom)`，也不用 `5rem` 等固定值近似 tabbar 几何。
- `apps/web/index.html` 的启动壳在应用 CSS 加载前独立渲染，只绘制主题背景与居中的品牌标识（图标与品牌名），不伪造 navbar、侧栏或内容表面；背景优先使用首帧脚本写入 `html` 的主题背景，`--boot-bg` 只作为脚本执行前的兜底。启动壳不复制 `--layout-*` 几何 token，也不承诺与 React 壳层的布局对齐，避免把过期的壳层结构画进首帧。启动壳位于 `#root` 之外；React 首次提交并完成绘制后由 app 层触发淡出并从 DOM 移除，`prefers-reduced-motion: reduce` 时直接移除。
- 新页面按 mobile-first 编写：`sm` 用于显示次级信息或恢复横向工具栏，`md` 用于中等宽度布局，`lg` 与 `xl` 才扩展为双栏或多栏。所有视口断点必须来自下方 Breakpoints 表，不要新增未登记阈值；日常页三栏等既有组件使用表中已登记的专用断点。
- 页面滚动条当前全局隐藏，避免切换页面或列表时因系统滚动条出现导致布局左右跳动。文本和控件要在移动端自然换行，不允许为了保留桌面布局而裁剪有效内容。

#### Viewport Contract

- **应用壳**：普通浏览器使用 `100dvh`，跟随地址栏收放；`display-mode: standalone`、`display-mode: fullscreen` 与 `html.la-pluma-standalone` 使用 `100lvh`，让固定导航贴住物理屏幕边缘。`--layout-viewport-height` 是壳层视口高度的唯一来源，启动壳的 `--boot-viewport-height` 保持同样的分支。
- **能力兜底**：不支持 `dvh` 时回退到 `100vh`，不支持 `lvh` 时同样回退到 `100vh`；`dvh` 兜底位于 standalone 的 `lvh` 覆盖之前，`lvh` 兜底保留在最后，顺序保证缺少对应能力时仍落到 `vh`。
- **弹层**：需要限制高度的 Dialog 使用 `--layout-dialog-max-height`（`calc(100dvh - 2rem)`），移动 Sheet 使用 `--layout-sheet-max-height`（`85dvh`）；该 token 只服务于确有高度上限的弹层，不是所有 Dialog 的默认约束。两者都带 `vh` 兜底，弹层不手写裸 `dvh` 高度。
- **局部例外**：`chrome.css` 的 more-sheet 使用 `min(32rem, 86dvh)` 并前置 `86vh` 兜底；`ScrcpyDeviceView` 沉浸层使用 `h-dvh w-screen`，按设备画面自身的全屏契约处理，不使用壳层 token。两者是仅有的局部例外，不扩散到其他页面或弹层。
- **页内固定块**：日志控制台这类随页面滚动的固定高度内容使用 `svh`，并前置 `vh` 兜底，不随地址栏伸缩改变高度；只有壳层和弹层消费 `dvh`/`lvh`。
- **软键盘**：viewport meta 声明 `interactive-widget=resizes-content`，它是面向移动端软键盘的视口声明；Chromium 与 Firefox 已支持，Safari/iOS 长期未实现，WebKit 的实现于 2026 年 9 月落地、正式支持随版本发布，支持范围随渲染引擎与版本变化。仓库未在真机验证软键盘行为，不能视为跨平台生效。改动时保留 `width=device-width`、`initial-scale=1.0` 与 `viewport-fit=cover`。

#### Breakpoints

| 名称 | 阈值 | 用途 |
| --- | --- | --- |
| `sm` | 640px | 手机/平板分界；显示次级信息或恢复横向工具栏（Tailwind 默认） |
| `md` | 768px | 平板中等宽度布局（Tailwind 默认） |
| `workbench` | 900px | 自动化双列工作台；CSS 与 TSX 共用同一阈值 |
| `lg` | 1024px | 桌面壳层：显示侧栏、隐藏移动 tabbar（Tailwind 默认） |
| `flow-card` | 1200px | 自动化流程卡头部转为纵向密度 |
| `xl` | 1280px | 宽屏内容网格：概览双栏与汇总网格、养成分栏（Tailwind 默认） |
| `wide` | 1360px | 三列工作台：自动化/作业/肉鸽/设备画面 |

- 同一阈值只用成对区间表达：`width < Npx` 与 `width >= Npx`。禁止用 `max-width: N` 与 `min-width: N` 成对表达同一阈值，也不使用 `max-width: 1279px` 这类补偿值。
- CSS 使用区间语法，跨区间写 `(768px <= width < 1280px)`；JS `matchMedia` 用 `apps/web/src/shared/lib/breakpoints.ts` 的 `BREAKPOINTS` 生成同样的区间查询。`sm`/`md`/`lg`/`xl` 使用 Tailwind 默认具名变体，`workbench` 由 `@theme` 添加；`flow-card`/`wide` 仅用于 CSS 媒体查询。
- 命名 Tailwind 变体只允许 `sm`/`md`/`lg`/`xl`/`workbench` 及其派生；唯一登记项 `--breakpoint-workbench` 必须定义在 `styles/index.css` 且值与 `BREAKPOINTS.workbench` 一致。
- `@container` 查询由容器内容驱动，不属于视口断点，不受此表约束。
- 新增专用断点必须先在此表登记用途与内容依据，优先评估容器查询；未登记的 `min-[Npx]` / `max-[Npx]` arbitrary 断点不允许出现。
- 壳层结构几何断点（内容留白、navbar、tabbar 的切换）由 `styles/layout.css` 拥有；其他全局样式只能复用批准阈值，不得新增壳层阈值。

## Elevation & Depth

这是混合体系：普通内容面是平的，靠色阶和 1px 发丝线分层；只有 chrome、弹层、浮层和可点击卡片使用阴影。深度不是装饰，而是“这一层是否浮在另一层之上”的答案。默认基线以语义表面与发丝线构成 chrome。

### Shadow Vocabulary
阴影数值以 `apps/web/src/styles/index.css` 为准，此处只保留名称与用途。

- **Panel rest**：`surface-panel` 召唤层与独立面板的默认抬升，深浅主题各一套。
- **Summoned layer**：Dialog/Sheet、主题菜单、PWA 提示等被召唤的叠加层使用 `surface-panel` 或 shadcn `bg-popover` 的实色表面，阴影复用 Panel rest 或生成原语自带的 ring + shadow。
- **Control rest**：输入框、选择框和次级按钮的静态边界。
- **Floating chrome**：移动 tabbar 胶囊与“更多”圆钮的浮起阴影，由 `--shadow-floating` 提供。

通用颜色、背景、阴影和变形过渡保持约 160–180ms；开关 thumb 使用 240ms。新增 CSS 或 Framer Motion 动效必须尊重 `prefers-reduced-motion`；默认基线不使用 `backdrop-filter` 作为表面材质（shadcn 生成弹层的遮罩 scrim 除外）。

### Named Rules
**The Flat-By-Default Rule.** 普通卡片、列表和页面区块在静止状态保持平整。阴影只用于表达层级、可点击性或状态，不要给静态内容卡片加投影闪动或位移。

**The Liquid Glass Theme.** 液态玻璃是后续独立主题包的能力，不属于默认基线。shell chrome 与召唤层（Dialog/Sheet、主题菜单、PWA 提示等）的玻璃材质只能由该主题包提供，默认基线只使用语义表面、发丝线与实色阴影。分段控件不消费 `--glass-*`，共享 `SegmentedControl` 使用 `control-surface` 容器与品牌动作色选中态。设备画面默认扁平，由 device-mirror 域持有 surface 与控件样式，不随页面 kind 或样式加载顺序变化，也不消费主题玻璃。普通卡片始终不透明，避免整页都是玻璃导致可读性下降。主题包契约与降级要求见 [主题系统文档](docs/architecture/frontend.md#主题)。

**The Single Beam Rule.** `status-border-beam` 仅用于启动、连接或执行中的局部状态反馈，并通过 `is-active` 控制；完成、空闲和静态卡片不得常驻光效，也不要叠加第二条可见边框。

## Shapes

基线形状使用普通圆角：圆角足够柔和，但不做成大号“药丸卡片”。卡片和面板使用 `rounded-xl`（16px），Button、Input、Select 等表单控件使用 `rounded-lg`（12px）。连续曲率属于未来玻璃主题皮肤层的能力，当前基线不定义、不消费 `--continuous-radius`。

- `rounded-sm`（8px）：细小元素、默认边界。
- `rounded-[4px]`：Checkbox。
- `rounded-md`（10px）：小控件、紧凑标签。
- `rounded-lg`（12px）：Button、Input、Select 等表单控件、紧凑控件、列表项和局部容器。
- `rounded-xl`（16px）：卡片、面板、分段控件。
- `rounded-full`：胶囊、开关、头像和圆形状态点。

普通可见边框统一使用 `1px`，颜色使用 `var(--border)`；需要更明确分隔时使用 `var(--input)`。卡片、输入框、分段控件和普通信息容器不得按页面单独改成 `border-2` 或重色描边。`2px` 只用于复选框外框和勾选符号、层级引导线、加载圈等小尺寸控件的可辨识性；焦点环和阴影不是容器边框。

## Components

整体气质是**精密而克制**：控件像加工过的系统零件，尺寸和反馈都精确，但不以装饰、渐变或夸张动效吸引注意。所有可点击元素都有明确的 `focus-visible` 状态：`focus-visible:border-ring` 与 `focus-visible:ring-3 focus-visible:ring-ring/50`，不使用高饱和外发光。

### Buttons
- **Shape:** `rounded-lg`（12px），无边框；`Button` 的尺寸档位由 shadcn base-nova 提供。
- **Sizes:** `xs` 24px、`sm` 28px、`default` 32px、`lg` 36px；图标档 `icon-xs` 24px、`icon-sm` 28px、`icon` 32px、`icon-lg` 36px。手机断点和粗指针设备沿用同一紧凑档位，不额外放大。
- **Touch target:** 移动端与粗指针场景的交互行、菜单项、筛选行和面板控件可在调用点使用 `min-h-11`（44px）作为触达高度；它不是新的 size 档位，也不得用 `h-*`/`px-*`/`py-*` 改写其他控件度量。
- **Primary:** shadcn `bg-primary` 白字；hover 使用 `bg-primary/80`，不增加渐变或光晕。
- **Secondary / Outline:** Secondary 使用 `bg-secondary`；Outline 使用 `border-border bg-background`，hover 使用 `bg-muted`。
- **Danger:** 使用 `destructive` variant（`bg-destructive/10` + `text-destructive`），语义必须与操作后果一致。
- **Ghost:** 透明底、文字继承 `foreground`；hover 使用 `bg-muted`。
- **Disabled / Loading:** disabled 使用 `pointer-events-none`、`opacity-50`，关闭点击与 hover；loading 默认由调用点用 `disabled` + `aria-busy` 表达，并以 `LoaderCircle` 和进行中文案替换内容。需要保持文案稳定的局部命令按钮（如设备面板的查找与测试按钮、渠道切换）可只禁用并设置 `aria-busy`，不替换文案、不加图标。不要在调用处叠加 `h-*`、`px-*`、`py-*` 缩小标准控件。

### Inputs / Fields
- **Style:** 32px 高（`h-8`）、`rounded-lg`（12px）的 shadcn `Input`；`bg-transparent`、边框与状态色使用 shadcn 语义 token，深色模式由生成物的 `dark:bg-input/30` 叠加。
- **Error:** `aria-invalid` 触发 destructive 边框与 ring，错误文本使用 `form-error-text`。
- **Controls:** 二元启停使用 `Switch`（默认 32×18.4px 胶囊，`sm` 24×14px）；多选或参数组合使用 `Checkbox`（16×16px）；新增表单直接使用 `@/shared/ui` 的 `Input`、`Select`、`Checkbox`、`Switch`，字段行由 feature field helper 组合标签、错误与说明（`FieldHint` 承担说明，原语没有 `hint` prop）。`autoComplete="off"` 由消费点或 field helper 显式传入，生成原语没有该默认值。

### Cards / Containers
- **Corner Style:** shadcn `Card` 使用 `rounded-xl`（16px）。
- **Background:** `Card` 的 `bg-card` 为主要卡片与面板；`surface-soft` 为弱背景、状态条和次级容器；`surface-panel` 保留给主题菜单与 PWA 提示等应用自绘召唤层。
- **Shadow Strategy:** 静止卡片使用 `Card` 的 1px ring；只有卡片本身可点击时才使用 `surface-panel-hover`。召唤层使用 `surface-panel` 的静止阴影。
- **Border:** 1px 发丝线，不使用 `border-2`。
- **Internal Padding:** 卡片使用 shadcn `--card-spacing`（默认 16px，`size="sm"` 为 12px）；分节自持内边距的面板给 `Card` 加 `gap-0 p-0!`。
- 通用组件优先级：能用 `Card`、`CardHeader`、`CardTitle`、`CardDescription`、`CardAction`、`CardContent`、`CardFooter` 时优先使用组合；特殊布局使用 `surface-soft`；不要把页面区块做成层层嵌套卡片。

### Navigation
- **Desktop:** 固定 17rem 侧栏；顶部 `SidebarHeader` 承载非交互品牌标识，其下是单列工作区导航，底部固定干员身份区与每日语录。当前项使用侧栏强调背景与中等字重，不使用整行实心蓝；侧栏不使用玻璃框、搜索或图标底座。
- **Mobile:** 悬浮 4rem 胶囊 tabbar，底部安全区由 `--layout-tabbar-*` token 统一管理；右侧“更多”入口经 Sheet 承载次要页面。移动端隐藏侧栏与品牌，顶栏仍显示页面标题。
- **Shared State:** 两端复用 `Layout` 的 URL 路由和 active 状态；不要按 viewport 维护第二套导航状态，也不要让桌面侧栏样式扩散到移动底栏或“更多”Sheet。

### Dialog / Sheet
- **Frame:** 高度受限的表单、选择器与发现弹窗使用 `shared/components` 的 `DialogFrame`、`DialogBody` 与 `DialogFrameFooter`，不复制标题栏、关闭按钮、滚动体与页脚壳层；无高度上限的简单弹窗仍直接组合生成原语。
- **Sizes:** `DialogFrame` 使用 `md`、`lg`、`4xl` 三档宽度；其他生成原语组合按内容选择 `sm:max-w-md`、`sm:max-w-lg`、`sm:max-w-2xl`、`sm:max-w-4xl`，确认框使用 `AlertDialog` 的默认宽度。
- **Surface:** 使用 shadcn 生成物的 `bg-popover`、ring 与阴影；遮罩由 `DialogOverlay` 或 `Sheet` 原语提供。
- **Height / Scroll:** 高度受限弹窗的最大高度只取自 `--layout-dialog-max-height`，标题栏与页脚固定在滚动内容之外，只有 `DialogBody` 纵向滚动；不手写视口高度或另建滚动宿主。
- **Close:** 标题栏关闭按钮统一使用 `size="icon"`、`variant="ghost"`、`aria-label="关闭对话框"` 与 `X size-4`；保存或提交等待期间通过 `closeDisabled` 同时禁用按钮并拒绝 Escape 与遮罩关闭。
- **Safe area:** 弹层最大高度 token 已预留 2rem 视口边距；移动端软键盘与真机 safe-area 按 Viewport Contract 的声明处理，不在弹窗内再叠 `env(safe-area-inset-*)`。
- **Behavior:** 焦点陷阱、背景 `aria-hidden`、Esc 关闭、打开时锁定滚动、关闭后归还焦点由 Base UI 原语处理，页面不要自行实现；嵌套弹层按 React 父子关系组合。
- **AlertDialog:** 删除、清空等不可逆操作必须使用 `AlertDialog` 或应用层 `ConfirmAlertDialog`。`onConfirm` 可以返回 Promise；返回 `false` 或抛出错误时弹窗保持打开，错误在弹窗内展示。

### Feedback
按下面顺序选择反馈方式，不要用空状态伪装错误，也不要为同一结果重复显示多种提示：

| 情况 | 使用方式 |
| --- | --- |
| 字段校验失败 | feature field helper 传入 `aria-invalid` 与错误文本（见 Inputs / Fields）；错误显示时不叠加说明 |
| 控制台首次且没有本地缓存 | 控制台内部的 `DashboardSkeleton`；恢复或返回页面时先显示最后一次成功快照并后台刷新，不要重播整页骨架 |
| 局部内容正在读取 | `Loading` |
| 列表、流程或卡片无数据 | `EmptyState`，按容器选择 `compact` |
| 区域读取失败 | 在原区域显示可恢复的错误与重试操作；不要改成空状态 |
| 全局结果与错误 | `notify`（sonner `AppToaster`）；错误常驻到关闭，其他类型按默认时长收起，最多同时显示 3 条。同一流程使用固定 id 复用通知（如 `execution`、`statistics`、`logs`），完整 id 清单以 `shared/notifications` 调用点为准；有页内持续进度 UI 的执行域不发运行期进度通知，只有没有页内进度的命令型流程才用 `notifyProgress`；有终态文案时用同一 id 替换，没有终态文案时才 `dismissNotice` |
| 删除、清空等不可逆操作 | 使用 `AlertDialog` 或应用层 `ConfirmAlertDialog`；新代码不得使用 `window.confirm` |

日志控制台、养成筛选空结果等固定高度或高密度区域可保留专用状态样式。局部表单成功提示、日志提示等需要紧邻操作区或可手动关闭时，也可保留在面板内。全局通知统一走 `shared/notifications` 的 `notify`、`notifyProgress` 与 `dismissNotice`，由应用根挂载的 sonner `AppToaster` 渲染；撤销提示使用 `UndoToastCard`，不要让页面自建第二套 toast。

### Icons
- 普通功能图标优先使用已引入的 `lucide-react`；业务身份和概览图标优先复用 `Icons.tsx`。一级工作区标题与控制台一致，不添加装饰图标；不要在普通页面重复手写 SVG。
- 行内或文字旁图标使用 16px，常规操作和字段图标使用 20px，页面标题或大操作使用 24px。`icon-well` 只用于页面、概览和卡片的内容身份图标，不能包裹普通按钮图标。
- 无文字操作使用 Button 的 `size="icon"`（`icon-xs`/`icon-sm`/`icon`/`icon-lg`），调用时必须提供 `title` 和 `aria-label`；有文字的操作把图标作为 children 传入并加 `aria-hidden="true"`，图标尺寸由生成组件的内建规则处理，不要在调用处额外覆盖图标与文字间距或按钮尺寸。
- 装饰图标加 `aria-hidden="true"`；状态和结果必须同时提供可读文字或 `aria-label`，不能只依赖颜色和图标。

## Do's and Don'ts

各节 Named Rules 与正文规则已是完整清单，此处只保留不与它们重复的核对项。

### Do:
- **Do** 在手机和粗指针设备上沿用 shadcn base-nova 的紧凑控件度量，不额外放大表单控件，并检查 light/dark、loading、disabled、empty、error 以及长标题/长操作文案。
- **Do** 在 `viewport-fit=cover` 的安全区设备上确认 chrome 与页面内容没有双重留白。

### Don't:
- **Don't** 使用 `rounded-2xl`、`rounded-3xl` 或任意更大的圆角突破 `rounded-xl`；需要特殊造型时先确认是否应成为新的语义 token。
