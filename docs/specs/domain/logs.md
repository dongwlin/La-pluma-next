# 日志

本文件拥有日志记录语义、实时推流协议、观察会话边界与历史日志文件管理契约；不拥有前端展示细节与组件实现。

## 结构化记录（`logging.Record`）

服务端内存环形缓冲与 Run JSONL 持久文件统一使用 `logging.Record`：

- 基础标识：`seq`（单调递增序号）、`ts`（毫秒时间戳）、`level`（`debug`/`info`/`warn`/`error`）。
- 分类与可见性：`visibility`（`user` 面向用户默认视图，`debug` 调试明细；查询与订阅参数另支持 `all` 表示不过滤）、`source`（如 `maa`、`run`、`system`）、`kind`（事件类别）。
- 展示语义：`tone`（`default`/`muted`/`info`/`success`/`warn`/`error`/`rare`）、`cardSplit`（`none`/`before`/`after`）。
- 关联上下文：`runId`、`stepIndex`、`taskChain`、`taskId`、`what`、`subTask`。
- 负载：`summary`（已脱敏摘要）、`data`（已脱敏结构化字段）、`raw`（已脱敏且按 UTF-8 边界截断至 4096 字节的原文）。

## 实时推流协议（SSE）

`GET /api/logs/stream` 通过标准库 `net/http` 提供 Server-Sent Events 推流，复用与其余 `/api/...` 相同的 Bearer token 认证、角色鉴权（`RoleRead`）与 CORS 中间件，不接受 query 参数传递 token。

- 响应头：`Content-Type: text/event-stream; charset=utf-8`、`Cache-Control: no-cache`、`Connection: keep-alive`、`X-Accel-Buffering: no`，并通过 `http.NewResponseController` 解除全局写超时限制。
- 过滤与续传参数：
  - `runId`：可选；为空时推送全部 Run 及非 Run 记录。
  - `visibility`：默认 `user`；支持 `user`、`debug`、`all`；非法值返回 422 `application/problem+json`。
  - `afterSeq`：可选非负整数；同时兼容请求头 `Last-Event-ID`，两者同时存在时优先 `Last-Event-ID`；非法值返回 422 `application/problem+json`。
- 无丢帧回放与去重：连接建立时先向内存缓冲注册非阻塞订阅，再补发 `seq > afterSeq` 的匹配记录（`afterSeq == 0` 时补发最近 200 条）；随后按 `record.Seq <= lastSentSeq` 去重并进入实时推送循环。
- 慢消费者隔离：内存缓冲对所有订阅者采用非阻塞发送，慢客户端或断开连接不得阻塞执行主流程。
- 帧格式与心跳：每条记录使用 `id: <seq>`、`event: log`、`data: <JSON logging.Record>`；每 15 秒发送 `: keepalive` 注释心跳并立即刷新；监听请求上下文取消并及时退订释放通道。

## 查询与历史日志文件管理接口

- `GET /api/logs`：支持 `runId`、`level`、`visibility`、`source`、`kind`、`taskchain`、`subtask`、`profileId`、`keyword`、`from`、`to`、`cursor`、`limit` 查询。`visibility` 支持 `user`、`debug`、`all`（`all` 与空值一致，表示不过滤），非法值返回 422 `application/problem+json`。
- `GET /api/logs/files`（`RoleRead`）：扫描日志目录下的 `.jsonl` 文件，按修改时间倒序返回真实元数据列表 `{ "items": [{ "runId", "filename", "sizeBytes", "updatedAt" }] }`（`updatedAt` 为 RFC3339 UTC 时间字符串）。
- `POST /api/logs/cleanup`（`RoleAdmin`，幂等）：触发真实日志文件清理，请求体可选 `{ "maxAgeDays", "maxBytes" }`（缺省使用默认保留策略：7 天 / 500 MiB；显式传 `0` 禁用对应维度，负数返回 422），返回 `{ "removedFiles", "freedBytes" }`。

## 会话契约

- 日志页是统一日志观察入口，战斗与肉鸽不另建日志会话；实时与历史日志不进入 Query、不在前端持久化、不跨标签页共享。
- 同一时刻最多一个在途查询请求，过期响应不得提交；失败保留旧缓冲并显示错误，取消不显示为失败。
- Activity 隐藏或卸载停止读取并清理计时器，恢复可见立即重读；文档隐藏暂停；手动暂停不被恢复事件清除；进入历史停止实时并清空本地窗口，返回实时清除手动暂停并立即重读；文档隐藏不暂停历史。
- 清屏只隐藏当前页已显示记录，是本地可见边界，不调用服务端清空、不影响历史与后续服务端数据。
- 未知回调、字段与截断 JSON 保留原文；错误与警告不降级；重复折叠只合并连续的相同来源/级别/内容记录并保留可展开成员；导出使用折叠前、过滤后的源记录并保持来源顺序，空结果禁用；新记录检测按记录身份。

## 已知限制

- 只有带 Run 标识的日志写入持久 `.jsonl` 文件，其余仅存在于服务端内存环形缓冲，历史文件列表中不可见；服务端重启后内存缓冲序号从 1 重新开始，客户端若携带重启前的大序号 `Last-Event-ID`，小于等于该序号的新记录会被去重跳过。

