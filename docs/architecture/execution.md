# 执行身份与生命周期

本文件拥有 Run 身份、状态机、停止语义、计划链与设备占用的跨域契约；不拥有 HTTP 字段、各域提交与调度实现、服务端持久化细节。

## Run 是唯一执行事实

一次设备执行由服务端 Run 记录表示，身份是服务端生成的 Run ID；`GET /api/runs/{runId}` 与按状态过滤的 Run 列表是页面、自动化与总览的共同事实来源。浏览器请求返回、断网、页面卸载或 Core 子任务 idle 都不构成完成信号，只有 Run 终态（`succeeded`/`failed`/`stopped`/`interrupted`）表示完成。

| 状态 | 含义 |
| --- | --- |
| `queued` | 已受理，等待设备或 Core 队列 |
| `running` | 正在执行步骤或持有 Core 任务 |
| `paused` | `pauseAfterEach` 的步骤边界；服务端持久化等待继续或跳过，关闭页面不会结束等待，断网不会重试 |
| `stopping` | 已请求停止，等待当前任务或屏障收尾 |
| 终态 | `succeeded`/`failed`/`stopped`/`interrupted`，不可变；重复终态幂等，越级迁移冲突 |

Step 状态与 `result.completion`/`result.summary` 为投影与摘要；`unknown` 必要步骤导致 `interrupted`，绝不自动重试。启动恢复把遗留非终态 Run 转为 `interrupted`（记录恢复来源、前一状态与设备状态），执行恢复后不自动续跑；`paused` 同样转为 `interrupted`，重新打开页面只能观察或重新提交。

### 创建、幂等与资源许可

- 创建 Run 必须携带幂等键，作用域按 token、operation 与 profile 隔离；同键同输入跨重启重放原 Run，同键不同输入冲突。步骤直接是 Core 任务类型与参数；`onFailure` 默认 `continue`（继续执行后续步骤），`stop` 在首个必填步骤失败时终止 Run。
- `dryRun` 只编译并返回步骤预览与告警，不落库、不取设备。Fight 的资源消耗参数默认 0，非零需 admin 角色与显式资源消耗许可（并写结构化审计事件）；设备忙返回冲突且不消耗幂等键。
- `operationId` 保留领域语义（如手动任务流程、通用任务、计划链等），前端通过适配器映射展示模型，不把服务端字段直接当页面状态。
- 单 profile 任务流执行以独立 flow Run 运行：不创建或引用计划、不产生链进度；共享周计划、每日一次、伪任务与 Fight 多关卡编译规则，资源消耗同样需要 admin 与审计（编译语义见[日常流程与定时触发](../specs/domain/scheduling.md)）。

### 停止与继续

- 停止请求幂等：终态返回已结束，`stopping` 返回已在停止；`queued`/`paused` 直接进入 `stopped` 不等待 Core 停止事件；`running` 进入 `stopping` 并等待当前任务结束，启动前与已启动未取任务的竞态由屏障覆盖，不会无限等待停止事件。
- 停止模式缺省立即停止；`afterCombat` 仅当 Run 包含肉鸽/生息演算步骤时受理，否则返回不支持冲突；等待期间 Run 保持 `running` 并通过进度暴露等待意图，服务端判定战斗结束后再转入 `stopping`，无法判定则退化为立即停止，不把等待意图当终态。
- 继续仅接受 `paused`，转为 `queued` 并重新入队；跳过仅接受 `paused`，将下一个 `not_started` 步骤标为跳过并继续或结算；其它状态返回状态冲突，无待跳过步骤返回无步骤冲突。前端旧停止导出仅为兼容层，新调用一律按 `runId` 操作。

### Profile、计划链与设备占用

- profile 是账户与执行作用域（连接、实例选项、任务流、账户数据与输入快照）；有 profile 时至多且至少一个 active。计划绑定有序 profile、失败策略与定时；计划执行创建单一计划链 Run：按顺序跨 profile 串行，以首 profile 连接派生 `deviceKey`，创建时检查设备占用并在整个 Run 期间保持（不按配置释放或重取）；失败策略为停止或继续（继续记录失败并继续后续步骤）；用户停止后剩余 profile 保持 `pending` 不启动。
- 链进度保留 plan 归属和各 profile 结果摘要；当前步骤由服务端执行器推进，前端只做展示映射，不从旧模型字段推断完成。profile 连接可配置运行时启动/停止时机与自动重连，离线确认与运行时行为归[后端外部集成](backend-integrations.md)与配置文档；配置间客户端切换由各 profile 任务流负责，链不注入隐式步骤。
- 定时调度、游戏日与每日标记、触发幂等与不补跑契约归[日常流程与定时触发](../specs/domain/scheduling.md)；训练完成后的智能关卡回写归[养成](../specs/domain/training.md)。
- 设备执行按 `deviceKey` 串行并以全局 Core 队列排序；单 Core 实例意味着不同设备也会串行，这是已接受的能力约束。

## 前端执行控制器

- `features/task-execution` 的 `ExecutionController` 是唯一执行提交与观察所有者：持久化当前 tracked run 身份，提交使用幂等键防重复，观察 Run 快照并映射为页面既有展示模型；取消、断网或页面隐藏只影响观察，不推断失败或完成。
- 页面域按 profile 匹配所属 tracked Run，只观察、继续和停止当前配置发起的 Run；切换 profile 后上一配置的普通 Run 不在本页投影中，但仍在服务端继续。链式 Run 按计划与操作身份归属，可跨配置观察和停止；全局执行投影由消费方按自身配置过滤。
- 执行身份与本地状态使用的本地存储 key 保留既有前缀与兼容迁移；旧 Run/摘要字段按展示缺省处理，不推断成功；页面刷新、service worker 或旧断点迁移只恢复观察，不重放命令。
