# 统计与识别

本域维护仓库/干员识别编排、掉落与开放关卡读取、活动与导出展示。

## 页面与面板

- 统计页组合干员识别、仓库识别、掉落记录与设备画面布局；`game-data` 持有仓库/持有干员/干员目录与图标版本的共享 Query，`statistics` 持有掉落、开放关卡与识别命令所有者；所有账户级读取带当前 `profileId`，游戏级目录保持全局。
- 当前 tab 跟随 URL `?tab=operbox|depot|drops`；非当前面板仍读首屏数据但不渲染；掉落周期进入 Query key，目标周期无缓存时以同 profile 旧数据占位并显示读取中，失败回退最近成功周期并提示。

## 识别命令

| 操作 | 服务端接口 | 完成条件 |
| --- | --- | --- |
| 仓库识别 | `POST /api/runs`，`steps:[{type:"Depot",params:{enable:true}}]`，profileId 绑定当前配置 | 提交成功取得 `runId`；轮询 `GET /api/runs/{runId}` 到终态，`succeeded` 后读取 `GET /api/data/depot?profileId=` 获得含 `itemCount`/`items` 的快照 |
| 干员识别 | `POST /api/runs`，`steps:[{type:"OperBox",params:{enable:true}}]` | 同上，终态 `succeeded` 后读取 `GET /api/data/operbox?profileId=`；`allOpers` 含 `own`/多语言名，`recognition.status` 为 `complete`/`partial`/`missing` |
| 材料数据刷新 | `GET /api/training/operators?status=all`（读取服务端参考数据，无 Run） | 请求成功即刷新缓存；不触发设备命令 |

- 识别命令不是 Query，不自动重试或焦点重取；命令成功与快照解析成功分开，只有解析成功才写入 `game-data` 快照缓存并发布 `depot`/`operbox`/`catalog` 等失效。服务端无仓库快照返回空视图、无干员快照返回 `recognition.status=missing`；前端统计适配层在 `timestamp` 与数据均为空时返回 `data.snapshot_missing`（超时前视为尚未可用并继续轮询）；解析请求支持 AbortSignal，取消只结束本地等待。
- 所有者模块级单例：Activity 隐藏/重挂载不重建、不重复提交；提交使用稳定幂等键，中断后继续优先复用幂等响应与已有 `runId`，不重复执行设备命令。`run.not_found` 表示无法确认结果并提示失败，`run.state_conflict`/超时保留可重试入口。没有当前 profile 时拒绝识别，不回退其他配置。
- 快照写入 `game-data` Query 时先取消在途读取；统计页对自身写入的权威快照跳过自己发布的失效，Activity 隐藏期间完成的失效在恢复时补发。识别不修改自动化流程；材料刷新仅失效材料相关作用域。

## 掉落、活动与导出

- 读数接口：`GET /api/data/drops?profileId=&from=&to=&limit=`、`GET /api/data/drops/stats?profileId=&groupBy=stage|item&from=&to=`、`GET /api/data/stages/open?profileId=`、`GET /api/data/activity?profileId=`、`GET /api/data/operators`。今日掉落用开放关卡返回的 `gameDate` 作为 `from/to` 查询；掉落与掉落统计的 `from` 不得晚于 `to`；掉落统计将服务端 `items`/`stages`/`total`/`dailyTrend`/`dateRange` 适配为界面模型。
- 活动信息由服务端获取 `StageActivityV2.json`：资源或数据目录存在本地文件时优先读取（`source=local`），否则从 `LA_PLUMA_ACTIVITY_URL`（默认 MAA 官方 `api.maa.plus` 活动表地址）拉取（`source=maa`）并缓存到 `<LA_PLUMA_DATA_DIR>/cache/StageActivityV2.json`。缓存 10 分钟内复用，过期刷新携带 ETag/If-None-Match；刷新失败但已有缓存时返回 `stale` 与 failure，无缓存、本地读取失败或损坏时返回 `unavailable` 与 failure，不伪造活动。解析按请求 `clientType` 读取对应区服节点（仅 Bilibili 显式映射 Official）；其他区服节点缺失时返回不可用/空状态，不回退读取国服数据；`rerun` 兼容 `SSREOPEN` 键与“复刻/復刻/Reopen/Rerun/재개방”文案。不维护活动作业完成进度，旧 `activity-copilot-progress.json` 不迁移、不展示。
- 导出由前端从 `game-data` 只读快照生成，不新增服务端端点；入口为对应识别面板识别按钮左侧的“导出”下拉菜单，无可用快照条目时禁用，不依赖自动化可用性。仓库导出：ArkPlanner（`{"@type":"@penguin-statistics/depot","items":[{id,have,name}]}`）与 Lolicon（`{itemId:count}`）复制 JSON 到剪贴板，Markdown/CSV 下载为 `Arknights_Depot_Export.md`/`.csv`（列 `ID,Name,Count`），按 `count >= 0` 过滤。干员导出：合并 `data` 已拥有详情与 `allOpers` 目录生成全干员（未拥有 `own:false`，同名升变形态去重；缺少 `allOpers` 时退化为已拥有），字段为 `id`、`name`、`rarity`、`elite`、`level`、`own`、`potential`，不含技能/模组等一图流附加字段；剪贴板 JSON 与 JSON/Markdown/CSV 文件（`Arknights_OperBox_Export.json`/`.md`/`.csv`），Markdown/CSV 使用中文表头。
- 干员目录来自资源 `battle_data.json`；资源缺失/损坏时服务端返回空目录，不提供硬编码伪完整目录，前端回退同一 profile 的 OperBox 快照或显示空状态；目录缓存随资源重载失效。`GET /api/data/operbox` 的原始 `recognition.status` 可为 `complete`/`partial`/`missing`（缺少 `recognition` 或缺少 `allOpers` 目录的旧快照按 `partial` 返回）；前端统计适配层再把非 `complete` 统一映射为 `partial`，页面不单独展示 `missing`。

## 验证边界

识别命令与真实设备/快照读取、材料刷新数据完整性、掉落日期与统计口径需在真实服务核对；本页静态模型与交互在浏览器核对。真实回调/截图与识别准确性依赖 MAA 与设备，mock 结果不能替代。
