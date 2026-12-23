# 养成

本域维护养成队列、设置、计划预览与应用、材料展示与队列命令所有权。

## 页面与数据

- 队列、候选干员、材料面板、刷图计划与设置面板消费 `training` 领域 Query/命令；当前 profile 来自 `execution-profiles`。队列与设置保存在服务端 `settings.training` 文档（按 profileId 分桶，队列 revision 由成员与 elite 目标计算，不含设置）；不落本地 JSON，也不读写 TOML。
- 服务端接口：`GET /api/training/operators`、`GET/PUT /api/training/queue`、`POST /api/training/plan`、`POST /api/training/apply`。`GET /api/training/queue` 返回 `{queue,settings,revision,lastUpdated,gameDate,clientType,flowSync}`；`PUT` 支持 `queue`/`settings`/`revision` 部分更新，revision 冲突返回 `training.revision_conflict`；应用计划时 revision/游戏日/客户端类型/关卡开放校验失败返回 409 `training.plan_stale`。

## 队列命令

- 队列命令 owner 串行化所有 `add`/`remove`/`undo`/`reorder` 写入，基于最新权威快照构造完整 `PUT /api/training/queue` 队列（不依赖服务端单条增删接口），revision 冲突时重新读取后再写；写成功后写入 Query 缓存并发布 `training-queue`/`materials`/`training-plan` 失效，写后刷新失败带 `uncertain` 提示。命令与 pending 在 Activity 隐藏/页面重载后继续由模块级 owner 裁决。
- 候选列表由 `GET /api/training/operators` 返回，带 `recognition`（`complete`/`partial`/`missing`）汇总；非完整识别时未确认干员显示未知且不可加入，缺失材料数据时禁用并给出原因。全部目录补行复用 `game-data` 的干员目录与 OperBox 快照。

## 计划与应用

- 计划生成 `POST /api/training/plan`（`mode=current|all`）返回 `openStages`/`closedStages`、材料层级、理智与预计时间；队列为空或数据缺失返回明确错误。计划在客户端冻结队列 revision、设置 revision、游戏日与客户端类型，任一项变化即作废旧计划需重新预览。
- 应用 `POST /api/training/apply` 把当日开放关卡写为 profile taskFlow 中的 `Fight` 步骤（前缀 `training-`，保留普通关卡，替换旧训练步骤），同时保存设置并更新 `flowSync`；成功后发布自动化配置/计划作用域失效并刷新队列。部分成功/刷新失败保留已应用结果并显示重试入口；应用失败清空计划并提示重新预览。
- 设置修改同样通过队列 PUT 写入当前 profile，`autoSwitch`/`notifyOnComplete`/`useMedicine`/`useStone` 字段校验由服务端完成；隐藏字段保留。

## 验证边界

队列/计划/应用可在真实服务与浏览器中核对；材料与掉落计算依赖挂载的参考数据，真实设备识别快照影响候选拥有状态。未配置参考数据时页面应显示空/警告，不得判为代码失败。
