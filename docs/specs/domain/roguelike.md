# 肉鸽

本域维护集成战略/生息演算的模式、配置字段、Core 任务参数构造与执行进度投影。

## 页面、配置与命令

- 页面壳与工作区组合模式分段、主题、设置、进度面板与底部执行操作；配置草稿经 `user-config` 单一通道保存到当前 profile 的 `config/ui.roguelikeTasks`，页面不另建写队列。
- `RoguelikeWorkspace` 持有当前模式与字段校验，提交前把主题、模式及当前生效高级字段构造成 Core `Roguelike`/`Reclamation` 参数（`buildRoguelikeDynamicTaskConfig`），按 Core 字段下发。主题/模式/字段合法性同时由前端校验与 Go `domain/task` 参数归一校验拒绝。
- 高级字段按主题与模式做可见性、默认值、整数范围和列表笔数校验：BlackFlow 的 `blackflow_strategy`、`blackflow_cultivation_target`、`blackflow_start_animals`（0–2 项，羽蛇最多一项）、`blackflow_start_rewards`（位掩码）、`blackflow_start_utopia` 与优先级、`find_playTime_target`（界园模式 20001 必填）、种子开局等；生息演算 `tools_to_craft` 在需要制作工具时显式填写，`increment_mode`/`num_craft_batches`/`clear_store` 按 Core 语义透传。
- 执行由 `useRoguelikeExecution` 经 `task-execution` 控制器提交一条 `run_task` 的 `Roguelike`/`Reclamation` Step，profile 归属与停止目标走服务端 Run 身份；提交与活跃锁定期间禁用配置编辑。停止支持 `after-combat`：页面 `StopMode` 使用 `after-combat`，提交 `POST /api/runs/{id}/stop` 时映射为 `mode:"afterCombat"`，仅肉鸽/生息演算受理（上游 MaaCore 无对应模式，等待判定由 Go 服务端实现）；等待状态由 Run `progress.stopIntent`/`pendingStop` 派生，等待中点击立即停止会覆盖意图。停止成功以 Run 进入 `stopping`/终态为确认，15 秒未确认解锁重试。

## 执行进度与摘要

- 活动 Run 从 `progress.roguelike` 读取服务端投影（`theme`、`mode`、`currentFloor`、`currentNode`、`combat`、`investment`、`recentEvents`、`recentRuns`、`settlement`、`blackflow` 等）；生息演算读取 `progress.reclamation`（`phase`、`currentAction`、`currentNode`、`events`）。`task-execution/api/runMapping.ts` 将两者映射为既有 `progress.roguelike` 模型，`runProgress.ts` 只解析该模型，不重新计算事件。
- 终态结算与关键摘要来自 `result.summary`（或 `error.details.summary`）及 `result.steps[].data`；展示层区分 `settlement`、`investment`、事件/选项、BlackFlow 里程碑/路线/策略、生息演算动作与任务链状态，未观测字段显示未知/缺省，不补伪造 0。
- 摘要文案与颜色由 `runSummary.ts` 纯函数生成；活动/失败/停止/中断的运行终态通知由 `useRoguelikeExecution` 通过固定 `execution` 通知 id 发送，临时失败原因来自 Run error 或摘要 message。

## 验证边界

主题/模式/列表/资源参数发送与进度展示可在浏览器或 API 层核对；真实事件序列取决于 MaaCore 回调与设备，不能由前端 mock 或临时脚本证明。真实回调覆盖与设备联调记录在发布证据中保留，不提交回归脚本。
