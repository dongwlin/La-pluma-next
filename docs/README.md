# 文档索引

本文件按阅读任务列出仓库的长期文档。

## 使用与部署

| 文档 | 内容 |
| --- | --- |
| [功能概览](guides/features.md) | 总览、日常流程、定时、作业与肉鸽、数据与养成、通知 |
| [配置与跨平台支持](guides/configuration.md) | MAA 目录、设置页能力范围、ADB、预览与通知 |
| [部署指南](guides/deployment.md) | Docker、Core/资源安装、环境变量、HTTPS/PWA、子路径与 Compose |
| [迁移、回滚与恢复](guides/migration.md) | 旧服务切换、迁移数据归属、备份恢复、恢复模式与回滚演练 |
| [HTTP API 与 OpenAPI](api/http.md) | 鉴权、Run、任务目录、领域端点与 problem+json |

## 架构与契约

| 文档 | 内容 |
| --- | --- |
| [架构与技术栈](architecture/README.md) | 前后端边界、技术栈与代码边界 |
| [前端架构与所有权](architecture/frontend.md) | 分层、状态所有者、URL/Activity、兼容入口、主题与组件规则 |
| [执行身份与生命周期](architecture/execution.md) | Run 身份、状态机、停止与继续、计划链、设备占用、前端执行控制器与作业集/队列 |
| [服务端运行时与持久化](architecture/backend-runtime.md) | 装配顺序、中间件与访问边界、探针与就绪、启动/关闭、SQLite 持久化与迁移 |
| [后端外部集成](architecture/backend-integrations.md) | MaaCore、ADB、文件/参考数据与资产、PRTS、维护更新、通知与内置预览边界 |
| [前端数据层](architecture/data.md) | 配置持久化、Query 缓存与键、只读请求、共享资源归属与失效 |
| [maa-go 绑定](../packages/maa-go/README.md) | 独立的 Go module：引入方式、最小用法与原生部署要求；公开契约见其包注释 |

## 领域与运行时契约

| 文档 | 内容 |
| --- | --- |
| [总览](specs/domain/dashboard.md) | 五路业务读取、完整快照、预览入口与执行卡片 |
| [自动化](specs/domain/automation.md) | 流程编辑、排序、定时、执行摘要与基建排班编辑 |
| [作业](specs/domain/combat.md) | 面板组合、搜索与预览、作业集视图、本地作业队列与执行接线 |
| [肉鸽](specs/domain/roguelike.md) | 模式与字段、Core 参数构造、执行进度 |
| [统计与识别](specs/domain/statistics.md) | 数据读取、掉落与活动、识别命令与导出 |
| [养成](specs/domain/training.md) | 队列命令、设置版本、计划有效期与编排 |
| [日志](specs/domain/logs.md) | 页面交互、实时流、历史会话与清理 |
| [设置](specs/domain/settings.md) | 页面布局、配置编辑与保存、通知渠道、设备连接、资源源、预览/身份、组件更新与自动更新 |
| [设备预览](specs/domain/device-preview.md) | 共享画面会话、状态模型、预览设置与服务端信令运行时 |
| [日常流程与定时触发](specs/domain/scheduling.md) | 计划构建、步骤编排、cron 注册、通知与养成回写 |

## 工程规范

| 文档 | 内容 |
| --- | --- |
| [测试规范](specs/dev/testing.md) | 临时测试边界、验证归属、修 Bug 留痕与判定 |
| [代码注释规范](specs/dev/code-comments.md) | 默认零注释、允许的例外与禁止项 |
| [Git 规范](specs/dev/git.md) | commit message 与分支命名 |
| [文档与 AGENTS 编写规则](specs/dev/documentation.md) | 单一事实来源、删除/保留、过程档案、AGENTS 引用方向 |

## 开发与维护

| 文档 | 内容 |
| --- | --- |
| [开发指南](development/README.md) | 多 worktree、样式治理、文件类型与检查入口 |
| [维护说明](development/maintaining.md) | 分支、发布、镜像、兼容标识、外部依赖与回滚 |
| [设计规范](../DESIGN.md) | 视觉规则、层序/断点/视口契约、token 与主题单一来源 |
| [产品上下文](../PRODUCT.md) | 产品定位、用户、操作语境与品牌约束 |
| [CI 与工作流说明](../.github/workflows/README.md) | 质量门禁、镜像发布与本地复现 |

性能采样的方法与指标限制随工具维护在 [apps/web/scripts/browser/performance/README.md](../apps/web/scripts/browser/performance/README.md)。任务过程和一次性证据不加入现行文档索引。
