# 服务端运行时与持久化

本文件拥有 Go 服务端的装配根、探针与准入、启动/关闭、SQLite 持久化与迁移边界；不拥有 HTTP 端点语义、外部集成实现与领域规则。

## 装配与生命周期

- `apps/server/internal/app` 是唯一组装根：解析参数、读取环境配置、准备数据目录、获取实例锁、准备迁移与恢复、装配服务与 HTTP、处理信号与关闭；入口 `cmd/server` 只解析参数并调用组装根，CLI 子命令不启动服务。`os.Getenv`/`LookupEnv`/`Environ` 只允许在 `internal/infra/config`。
- 启动顺序保持：任务流/计划等持久化数据与迁移先完成，再打开长期 Core 与启动服务；Core 缺失或损坏记录警告并返回 unavailable，不阻止控制面 HTTP 启动，但 readiness 为未就绪。
- 迁移前备份数据库与旧数据，失败恢复备份并写恢复状态；旧 JSON 只读、不移动、不改写，坏输入按恢复或隔离分类，不静默迁空；迁移版本一旦发布不可回改，schema 版本以迁移记录为唯一来源。具体迁移步骤与恢复演练见[迁移手册](../guides/migration.md)。
- 启动恢复把遗留非终态 Run 转为 `interrupted`，记录恢复来源与前态/设备未知状态，不自动续跑；`paused` 同样不续跑。
- 进程维护更新在进程内完成 Core/资源重载，不退出进程；普通信号在超时预算内按维护、调度、Run 收尾、HTTP、预览、Core 的顺序释放；异常终止由下次启动恢复为 interrupted。
- 单数据目录只允许一个服务进程；多进程共用数据目录与设备不在支持范围内。设备执行按 `deviceKey` 串行，单 Core 实例意味着跨设备也串行（已接受能力约束）。

## 访问边界与探针

- `/health` 只表示进程存活，不探测设备或外网；`/readiness` 仅在服务已监听、Core 可用且设备已对账时返回就绪，否则 503；二者不要求 token、响应不含路径/凭据/底层错误。设备离线不自动翻转已对账状态；Core 会话故障或维护重载期间回到未知并关闭调度准入与 readiness。Run 创建不要求先手动对账，执行前按 profile 确保连接（集成边界见[后端外部集成](backend-integrations.md)）。
- 无 token 模式不限制来源、Host 或转发头，所有请求按本地管理员访问；token 为可选保护，配置后按 Bearer 与角色校验。角色检查在每个 HTTP operation 声明。CORS 默认关闭，仅显式 allowlist 启用且不带凭据。
- 访问日志、请求 id、panic 恢复、安全头、鉴权/角色与限流构成固定中间件边界；新增 API 必须声明 operationId、角色、安全级别与幂等属性，启动自检核对 operationId 唯一与 OpenAPI 一致。接口契约见[HTTP API 与 OpenAPI](../api/http.md)。
- 前端构建产物内嵌提供静态资源，API、探针、游戏资产与旧 `/webrtc-signaling` 保留前缀不受 SPA 回落影响；旧前缀返回 problem+json 404；静态资源按类型设置缓存与 CSP，具体头与哈希以代码为准。

## 持久化

- 唯一应用状态库是 SQLite 状态数据库；迁移前备份、失败恢复、旧 JSON 只读与坏数据隔离规则如上。Run 状态变更、revision 与事件序号同源事务写入；`paused` 是服务端持久状态。
- `profiles.active` 至多一行且在有 profile 时恰好一行；启动时若数据库没有任何 profile（包括既有已迁移空库），自动创建一个 active 的「默认配置」并沿用环境默认连接；已有 profile 与旧数据迁移结果保持原样且不重复创建；计划、profile 关联与定时持久化，调度重启后从数据库重建，不依赖页面。
- 设置文档按固定 namespace 暴露（`ui`、`automation`、`notifications`、`preview`、`maintenance`），内部训练与每日标记文档不对 API 直接暴露；写入使用乐观并发 revision，冲突返回领域冲突错误；凭据只存设置文档，不进日志、诊断或错误体。
- 大型 Run 结果外置到数据目录并记录引用、大小与校验和，不影响终态；日志写入有界内存窗口与按 Run 的 JSONL 文件，按保留策略清理，不写数据库大字段。日志读取与保留策略边界见[后端外部集成](backend-integrations.md)。
- 文件系统必要对象：Copilot 导入文件、基建排班、参考数据、日志、结果外置文件与旧数据迁移输入；不生成 profile TOML 与临时任务文件；账户数据路径经 profile 目录服务解析，不手拼路径。

## 恢复与关闭

- `--recover` 与自动 crash-loop 恢复页仅绑定回环地址，静态展示错误码、失败步骤、备份路径、报告与数据目录；不提供业务 API，不调用 Core/ADB。修复后清除启动状态文件重启即可退出恢复模式。
- 正常关闭等待 Run 收尾、HTTP 关闭、预览资源释放与 Core 关闭；维护任务在进程内完成重载，不触发进程退出；异常终止由下次启动恢复为 interrupted。
- 运行时、探针与迁移检查以真实服务与数据库人工核对；静态构建/vet 不证明运行时行为。
