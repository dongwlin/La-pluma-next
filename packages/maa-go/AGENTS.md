# maa-go 维护指南

本指南拥有 maa-go 的分层所有权、ABI 声明与符号策略、并发不变量和改动核对项；不拥有公开 API 契约与引入部署说明。

## 分层所有权

公开包名是 `maa`。公开层负责公开输入的校验编排、进程门、`Core` / `Session` 状态、能力快照、事件、异步结算与错误语义，校验公开类型的函数与类型同文件；`internal/validate` 只提供不依赖公开类型的输入校验原语（字符串、绝对路径、完整 JSON object）；`internal/native` 只负责 raw 函数表、符号策略、C 字符串与有界复制、平台 loader 与 callback trampoline。

## ABI 声明与符号策略

- ABI 检查使用显式头文件或有来源的未版本化快照，不固定发行版本。
- raw 字段名对应 C 符号去掉 `Asst` 前缀；保持 C 宽度、参数顺序、指针角色和 void 返回语义，不用 Go `bool` / `int` 替换 ABI 类型。
- `internal/native/api.go`、`internal/native/symbols.go`、`internal/native/callback_types.go` 必须无条件参与构建。
- required 符号缺失 fail-fast 并返回带 `Op` / `Path` / `Symbol` 的 `LoadError`；optional 符号缺失只关闭对应 capability。
- 不绑定同步的 `AsstConnect`、`AsstAttachWindow`（上游注释已标废弃，由 Async 版本取代）与 `AsstCreate`（实例只经 `AsstCreateEx` 创建）。
- 窗口绑定符号只在 Windows 解析；`AsstGetMapLevelKey`、`AsstGetItemName` 等 optional 能力无稳定兼容保证，按 capability 判定，不用版本字符串猜测。
- 宿主信号处理器的保存/恢复只在 Linux amd64/arm64 生效，结构体布局按这两个架构的内核 `sigaction` 写死；其他平台是空实现，不要在未核对内核布局前放宽 build tag。

## 并发不变量

本节只列实现公开生命周期、事件与异步规则时不能破坏的内部约束。

- `Session.callMu` 串行化全部 handle native 调用；`Session.stateMu` 是唯一状态线性化点；`Core.mu` 保护函数表与生命周期状态，覆盖进程级 native 调用、`NewSession`、`Unload` 与 `Close` 状态切换，`Version`/`Capabilities` 在 Open 后不可变。Session 内 `callMu → stateMu` 是唯一嵌套，`stateMu` 不跨 native 调用或等待持有。
- `Session.Close` 只选举一个关闭者并调用一次 `Destroy`，不调用 `Stop`。`Destroy` 在释放 `stateMu` 后、持有 `callMu` 时执行，允许其同步回调通过 trampoline。
- `Core.Unload` 只在 Session 已关闭后调用；卸载成功才允许重新 `Open`，卸载失败保持 Core 可用且不得清空函数表。`Open` 在库加载后的失败路径必须尝试 `table.Unload`，卸载成功才复位门并允许重试，卸载失败或 `LoadCleanup` 进入永久 `processUsed`。`Core.Close` 先把状态置为 `coreClosing` 再关 Session，期间 `NewSession`/`LoadResource`/查询返回 `ErrClosed`，卸载失败回到 `coreOpen`。
- callback 只经 trampoline 读取原生内存；generation 单调递增并拒绝旧回调。分发器不等待读者，队列满时显式故障而不是阻塞原生线程。
- 早到的异步完成使用单槽与 watermark 保存；重复、回退、负 ID 或与早到结果不匹配的 ID 按致命协议破坏处理。
- 输出缓冲按 `AsstGetNullSize` 探测，探测初值等内部参数保持常量；借用指针和字符串必须逐字节有界复制，不泄露内存视图。
- binding 不伪造超时或强制回收，故障后不自动重连或重试。

## 改动核对

- 新增或改变绑定、公开面时，同步核对 raw 声明、required/optional 与平台策略、注册包装与公开入口，并更新公开包契约。
- 上游新增以裸名加载的 Windows 插件时，同步 `loader_windows.go` 的预加载清单。

## 延伸阅读

| 入口 | 用途与阅读时机 |
| --- | --- |
| [公开包契约](doc.go) | 修改公开 API、输入/输出、并发、取消和关闭行为前读取 |
| [包说明](README.md) | 核对引入方式与原生部署要求时读取 |
