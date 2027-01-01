# 迁移、回滚与恢复

本手册覆盖从旧 Node/maa-cli 服务端切换到 Go 服务端的操作顺序、数据归属、回滚边界与恢复模式；部署参数归[部署指南](deployment.md)。

## 切换前准备

1. **停止旧服务**：等当前 Run 进入终态（超时/人工停止后由服务端记为 `stopped`/`interrupted`），确认 ADB 执行退出；旧外部 ScrcpyOverWebRTC 信令服务与设备端 Agent 不再被旧容器使用。不要在新旧进程之间共享数据目录或设备。
2. **完整备份**：停止旧服务后复制整个数据目录（Compose 默认 `./docker-data/` 与旧镜像的 `data/`）、`MAA_CONFIG_DIR`、MAA 数据/状态目录；旧实时预览目录可按需备份但新服务不再读取。保留旧镜像 tag/digest 与旧 compose 文件；Go 镜像启动时也会生成 pre-migration 备份，但切换前的手工备份是回滚的唯一可靠基线。
3. **确认挂载路径**：按部署指南把旧 `/root/.config/maa`、`/root/.local/share/maa`、`/root/.local/state/maa` 内容迁到 `/app/config/maa`、`/app/data/maa`、`/app/state/maa`，保留旧目录；`/app/server/data` 路径不变。旧 `/root/ScrcpyOverWebRTC` 与 `/app/data/webrtc` 不再迁移或挂载。
4. **记录基线**：保存旧版本的数据目录清单、关键文件校验和、Core/资源版本、设备地址与模拟器/Android 版本、旧镜像 digest。
5. **准备 Core/资源**：新镜像不内置 MaaCore；确认 `/app/data/maa` 有 `libMaaCore.so` 与 `resource/`，或用部署指南的 `core install`/`resource install` 预置。先用 `lpn-server core verify` 验证。

## 切换步骤

1. 停旧容器/进程，确认无活动执行；如果旧进程写入 JSON 文件，等待文件落盘并完成备份。
2. 用新的 Go 镜像与同一组数据/配置/状态卷启动容器，设置 `LA_PLUMA_HOST`、`PUID`/`PGID`、`LA_PLUMA_DATA_DIR=/app/server/data`；需要 token 保护时再配置 `LA_PLUMA_TOKEN`（可选）。保留旧版本镜像 tag 以便回滚。
3. 首次启动执行 SQLite 迁移：
   - 实例锁 → preflight → `VACUUM INTO` 与旧 JSON 副本备份 → goose v1–v6 前向迁移 → 校验 → 打开服务；
   - 迁移报告写 `<LA_PLUMA_DATA_DIR>/migration-report.json`，备份位于 `<LA_PLUMA_DATA_DIR>/backups/pre-migration-*`；
   - 失败时不启动业务 API，写入 `recovery-state.json`，按“恢复模式”处理；不得删除数据库或旧文件绕过。
4. 检查 `/health` 为 200；`/readiness` 在服务自动对账完成前可为 503 `{"status":"not_ready"}`，这是预期行为，不代表迁移失败。
5. 检查迁移报告与数据：`GET /api/profiles`、`/api/plans`、`/api/config/{ui,automation,notifications,preview,maintenance}`、`/api/training/queue`、`/api/data/...`；确认 active profile 唯一、任务流与计划完整、控制台无迁移警告未解释。
6. 等待设备在线后的自动对账（或手动执行 `POST /api/device/reconcile` 与 `POST /api/device/connect`），待 `/readiness` 返回 200 `{"status":"ready"}`。
7. 浏览器冒烟：概览、日常、作业、肉鸽、养成、数据、日志、配置页面加载；执行一条最低成本的 Fight/停止/日志读取与截图，确认 Run 终态、设备释放与调度重注册。再开放定时任务与外部访问。
8. 保留旧镜像与备份至少一个发布周期；确认稳定后再清理临时演练数据。

## 数据归属与不可回滚点

| 旧数据 | 迁移后位置/处理 |
| --- | --- |
| 旧 `agent-runs.json` 活动/终态 Run | 迁入 `state.db` 的 `runs`/`run_events`；活动 Run 在迁移/恢复时转 `interrupted`，不自动续跑；旧 `(operationId, idempotencyKey)` 仅保留审计用途，新幂等作用域不复用旧键 |
| `user-configs/execution-profiles.json` / 旧 `automation-tasks.json` | profiles/plans/plan_profiles/plan_schedules 行；taskFlow 归一，Fight `params.stages` 与 `smart`/`pinned`/`trainingOperators` 标记保留不再拆成独立条目；`automation-tasks.json` 仅在无 execution-profiles 文档时生成合成 profile/plan；非 UUID 的旧 MAA profile 需经 `POST /api/profiles/import` 显式导入 |
| `user-configs/notification.json`、`auto-update.json`、`cli.toml` 维护设置、`combat-tasks.json`、`roguelike-tasks.json`、`ui` | 分别迁入 settings 的 notifications/maintenance/ui；旧凭据保留在设置文档中，日志/诊断不回显 |
| `user-configs/training-queue.json` 与旧 `depot.json`/`operbox.json`/掉落记录等账户数据 | 养成队列迁入 settings `training`，识别快照与掉落迁入 `recognition_snapshots`、`drop_records`；旧文件只读保留，损坏逐条 quarantined/recovery；旧 `activity-copilot-progress.json` 不迁移、不导入 `copilot_progress`，只随旧文件只读归档 |
| `execution-profiles.json` 的 profile 数据目录 `/app/server/data/profiles/<uuid>/` | 保留为账户文件与迁移输入；旧 maa-cli profile TOML 只读迁移输入，新运行期不再生成/写入 TOML |
| 参考数据（materials/operator-materials/material-formulas/penguin-drop-data） | 不随镜像发布；服务端在线拉取并转换缓存到 `<LA_PLUMA_DATA_DIR>/cache/reference/`，无需部署侧准备；旧版手动放置的文件不再读取 |
| 旧日志与预览缓存 | 诊断/可重建数据；新服务日志写 `<LA_PLUMA_DATA_DIR>/logs`，旧日志不自动迁移。旧 `/root/ScrcpyOverWebRTC`、`/app/data/webrtc` 与设备端 `cloudphone-agent` 不属于新服务数据，可按下方专节清理 |

旧 JSON 文件除 v3 成功回放时清理 `.execution-profiles-migration.json` 在途标记外不改写、不移动；迁移失败报告中的 recovery/quarantine 文件优先保留证据。数据库固定为 `<LA_PLUMA_DATA_DIR>/state.db`，版本只由 `goose_db_version` 记录。

**不可回滚点**：新服务写入 SQLite 后产生的新 Run、掉落、配置与识别数据不会写回旧 JSON；旧服务镜像无法读取这些新数据。回滚窗口自切换后首次写入新库起，回滚将丢失这段时间的新数据，必须在发布说明中写明。已使用新增字段/新业务状态后只能前向修复。

## 回滚演练

回滚前确认新服务无活动 Run、无设备占用、无进行中的维护更新任务；停止新服务。

1. 用切换前手工备份恢复旧数据目录、MAA 配置/状态、预览目录；若只回滚代码且接受丢失新数据，可直接使用旧数据目录的备份副本。
2. 启动旧镜像/旧版本；确认 `/health` 与旧 `/readiness`（旧版本 200）、旧 Run 可读、旧配置/计划/通知可读。
3. 记录 RPO/RTO：
   - **RPO** = 最近一次 pre-migration 备份或切换前手工备份；切换后到回滚时的数据不可恢复。
   - **RTO** 由恢复备份卷、启动旧容器、核对旧 API 的时间决定；演练时记录实际耗时与备份大小/校验和。
4. 恢复旧服务后若需再次切换，按本手册重新执行；不要复用已迁移的 `state.db` 混用新旧服务。
5. 演练证据留存：备份 SHA、镜像 digest、旧服务 readiness、抽样读取结果、耗时、操作者与时间；证据放发布记录，不写进仓库测试数据。

演练可使用真实数据副本与真实旧镜像完成；本地临时脚本、日志与目录用完删除。回滚演练通过不代表新服务的新数据可用旧镜像读取。

## 恢复模式与故障处理

- **启动失败/迁移失败**：进程退出；若已生成 `recovery-state.json`，`lpn-server --recover` 仅绑定 `127.0.0.1:$PORT` 返回静态恢复页，显示错误码、失败 step、备份路径、迁移报告与数据目录。恢复页无业务 API、不访问设备。
- **容器崩溃循环**：`startup-state.json` 记录连续启动尝试；达到 3 次后进程自动停留恢复模式（`startup.crash_loop`），避免重启策略死循环。修复配置/磁盘/迁移问题后，删除数据目录的 `startup-state.json`，再重启正常服务；已稳定运行 60 秒或正常退出会清理该状态。
- **迁移失败恢复**：按恢复页给出的备份目录恢复 `state.db` 及旧数据副本，或修复被报告/quarantine 的输入文件；不要把损坏文件静默删除后当空库启动。`migration-report.json` 保留每个版本 step、行数、skipped/quarantined、fieldDrops 与 warnings。
- **预览/设备故障**：不影响迁移与数据；设备状态 `unknown` 时 `/readiness` 503、调度触发暂停，设备恢复后自动对账重试或手动对账/连接后恢复；Run 创建不受此限制。

## 旧实时预览组件迁移

实时预览已内置到 Go 服务端并通过 profile 的 ADB 配置管理设备端 scrcpy-server；不再需要外部 ScrcpyOverWebRTC、`LA_PLUMA_WEBRTC_*` 变量、`agentd/run.sh` 或上游账号密码。升级时按以下步骤清理：

1. 停止旧外部信令服务（若独立运行）并解除旧容器对 `/app/data/webrtc` 或 `/root/ScrcpyOverWebRTC` 的挂载；这些目录只含旧服务二进制、日志与设备端 Agent 文件，核对后可按需备份并删除。
2. 从 `.env`、Compose 或部署环境中移除 `LA_PLUMA_WEBRTC_DIR`、`LA_PLUMA_WEBRTC_PORT`、`LA_PLUMA_WEBRTC_USERNAME`、`LA_PLUMA_WEBRTC_PASSWORD` 与 `LA_PLUMA_WEBRTC_HOST_IP`；旧变量仍被忽略但启动日志会提示，确认清理后不再告警。
3. 设备端无需运行 `cloudphone-agent`；旧进程如仍存在可在设备上结束，新服务在首次实时预览时按需把内嵌 `scrcpy-server-v5.2` 推送到 `/data/local/tmp/la-pluma-scrcpy-server-v5.2.jar` 并按会话启停。
4. Docker 部署改为发布媒体 UDP 端口（默认示例发布 `50000:50000/udp`；按需配置 token 或限制来源），移除旧的 `/app/data/webrtc` 卷；反向代理需转发 `/api` 并保留原始 Host，同时允许浏览器到 UDP 50000 的直连（`LA_PLUMA_PREVIEW_UDP_PORT` 可改成其他端口）。
5. 浏览器无需手工清理 `preview-storage`；旧版遗留的 `scrcpy_webrtc_auth_token` localStorage 已不再使用，可在站点数据中删除。重启服务后进入“配置 → 连接”确认 ADB 路径与设备地址已授权在线，再切换到实时预览验证画面与触控/按键。
6. 旧外部组件与目录在确认新实时预览正常前可保留作回滚准备；新服务不读取它们，回滚旧版本时再恢复外部服务、账号与设备 Agent。

## 首次发布后的运行基线

1. 检查 `state.db`、`migration-report.json`、`logs/`、配置快照与文件权限属于运行用户（`PUID:PGID`）。
2. 备份策略覆盖：`LA_PLUMA_DATA_DIR/state.db`（以及 WAL/SHM，停机备份最安全）、`state.db` 所在目录的 pre-migration 备份、`user-configs`、`profiles`（旧只读输入/账户文件）、MAA 配置/状态与 Core/资源目录；迁移到 Core/资源版本目录后，一并备份 `core-versions/`、`resource-versions/`、`core-active.json`、`resource-active.json`。
3. 上线后 72 小时内保持旧镜像、数据备份与回滚人可联系；完成长稳观察与真机矩阵后再删除旧镜像 tag。
