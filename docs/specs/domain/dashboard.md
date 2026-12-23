# 总览

本域拥有控制台总览的区域组合、完整快照刷新、设备画面入口与执行卡片。

## 页面与读取

- 五路业务读取：活动/开放关卡（`GET /api/data/activity`、`/api/data/stages/open`）、计划/调度执行投影（`GET /api/runs?state=active&limit=50` + `/state=terminal&limit=1` 与计划列表）、养成队列（`GET /api/training/queue`）、今日掉落（`GET /api/data/drops` + open stages gameDate）、当前活动 Run/快照（`GET /api/runs` 两路）。全部取得有效载荷才原子提交完整快照；单路失败保留旧快照、旧缓存与上次更新时间，只更新尝试时间与运行期错误信息。`ApiRequestError` 与取消不记控制台错误。
- `dashboardSnapshotRefresher` 单例：同一时刻一个读取，非 force 复用 promise，force 等待后补一次覆盖在途期间失效；离线不发业务请求但记录尝试；`dashboardStore` 做第二道形状校验并写入 `la-pluma-dashboard-cache` v1。首屏/5 分钟过期/缓存缺 status 触发刷新；订阅 `dashboard-snapshot` 等失效作用源；Activity 隐藏清理观察，恢复按补发失效刷新；网络恢复 force 刷新。
- 活动 Run 列表来自 `activeRuns`，按 `profileId`（链式回退 profile 名）展示配置名；其它配置的 run 不阻止当前配置启动，同设备冲突由服务端 `execution.busy` 拒绝。当前配置的执行卡展示服务端 Run 进度与停止操作，失败/终态只以 Run 为准。

## 设备预览与采样

- `DashboardPreviewEntry` 始终位于预览壳内，不随加载、执行阶段或样本条件卸载；预览会话归 `device-mirror`，总览消费共享 `usePreviewSession`/`usePreviewSnapshot`。快照按服务端间隔刷新，默认 `snapshot`；关闭/切换模式由共享预览控件控制。
- `useDeviceStatsSample` 保留设备采样 Query 入口，但 Go 服务端没有设备统计端点，`getDeviceStats` 适配层返回 `data:null`（不发起网络请求），因此旧温度/CPU 历史不会被伪造；若后续接入真实采样，`dashboardStore.updateDeviceStats` 仍执行边界校验与最多 36 点去重。采样失败/null 不覆盖成功快照，不参与完整快照有效性。
- 预览、执行观察与后台任务彼此独立；页面隐藏/卸载只影响本地观察，不推断或停止 Run。

## 验证边界

首屏完整快照原子提交、失败保旧、Activity 隐藏恢复、预览占位与执行卡状态需在浏览器核对；真实设备/活动/掉落内容依赖 Core/ADB 与参考数据。
