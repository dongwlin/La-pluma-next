# 维护说明

本文件拥有分支/发布流程、镜像维护、兼容性标识与发布前 soak 要求；不拥有架构、领域契约与部署细节。

La Pluma Next 是 [mps233/La-pluma](https://github.com/mps233/La-pluma) 的社区维护分支，自 2026-10 起独立维护，不再跟随上游分支。

## 分支与合并

- `main` 是集成分支，已开启分支保护，要求 `verify` 状态检查通过，并禁止 force push 和删除。汇总门禁定义在 `.github/workflows/ci.yml`，同时约束源码与适用的镜像检查；纯文档变更合入 main 时不再重复触发 CI。
- 日常改动使用主题分支，通过 Pull Request 合并。

## 发布流程

1. 在主题分支提前写好根目录 `RELEASE_NOTE.md`，覆盖更新为本次版本面向用户的发布说明（该文件后续长期保留，每次发版前改写并提交）；同时提升根目录 `package.json` 版本，通过 Pull Request 一起合入 `main`。子包不参与发布，保持 `0.0.0`。先只改版本与发布说明、不建 tag，避免 squash 合并后 tag 指向未进入 main 的旧提交：

   ```bash
   pnpm version patch --no-git-tag-version
   ```

   也可显式指定版本（如 `pnpm version 0.1.0-rc.1 --no-git-tag-version`）。版本上线前还需确认 `RELEASE_NOTE.md` 已包含未验证项、不可回滚点与 RPO 等发布说明要求。

2. 合并后更新本地 main，再为该提交创建并推送 annotated tag：

   ```bash
   git switch main
   git pull --ff-only origin main
   release_version=$(node -p "require('./package.json').version")
   git tag -a "v${release_version}" -m "Release v${release_version}"
   git push origin "v${release_version}"
   ```

3. CI 校验根版本及 main 归属，并行运行源码校验和原生双架构构建、启动检查。`verify` 汇总通过后发布多架构镜像。正式版更新完整版本、主次版本别名及 `latest`；预发布只产生完整版本标签。标签可覆盖，补发旧正式版本也会更新别名。
4. 镜像合并成功后，CI 的 `release` 任务以 `RELEASE_NOTE.md` 为正文创建或更新 GitHub Release：正式 tag 直接发布，带预发布后缀的 tag 自动标记为 prerelease；`RELEASE_NOTE.md` 缺失或为空时回退到 GitHub 自动生成的 release notes。重复运行或覆盖 tag 会更新已有 Release，无需再手工在 GitHub Releases 补充说明。

检查、权限、缓存与发布标签的规则见[工作流说明](../../.github/workflows/README.md)。main 推送不发布镜像，手动运行分支也只验证。

## 容器镜像

- 镜像地址：`ghcr.io/dongwlin/la-pluma-next`；镜像内为 `lpn-server` Go 二进制（内嵌前端）与 Debian slim 运行库/ADB/git，不包含 MaaCore。
- 首次发布后，在 GitHub Package settings 把镜像可见性设为 `Public`；私有镜像拉取前需要 `docker login ghcr.io`。
- 支持 `linux/amd64` 与 `linux/arm64`。发布前本地/CI 构建根路径与 `VITE_BASE_PATH=/la-pluma-next/` 子路径变体，并运行 `node scripts/ci/smoke-image.mjs` 核对非 root 运行、探针、鉴权、静态资源/CSP、HTTPS、旧数据迁移、恢复模式与 crash-loop；容器 smoke 不替代真机矩阵。
- 镜像发布与回滚：旧版本镜像 tag/digest 至少保留一个发布周期；升级流程与数据备份/回滚见[迁移、回滚与恢复](../guides/migration.md)。

## 兼容性标识

项目名称已改为 La Pluma Next，但既有部署与前端标识前缀保持不变，避免破坏已有配置和浏览器状态：

- 环境变量前缀 `LA_PLUMA_*`、`MAA_*`、`ADB_*`
- CSS 类名与 localStorage key `la-pluma-*`、`laPlumaToken`、`lpn-ui`、`preview-storage`
- HTTP 头 `x-request-id` 等请求/安全头约定；`Authorization: Bearer` 鉴权方案
- 旧 `/api/agent/*` 兼容层已按新 Go API 方案删除；需要迁移的调用方见 [HTTP API 与 OpenAPI](../api/http.md)

## 外部运行时依赖

- MaaCore 与游戏资源不随镜像发布：首装使用 `lpn-server core install --dir ...` / `lpn-server resource install --dir ...`，或挂载预置目录；在线 Core 更新从 MAA 发布源下载归档并校验可选 SHA-256，资源源支持 Git 仓库、本地目录与 MirrorChyan。维护更新成功后在服务进程内重载，不要求部署侧重启策略。
- 实时预览由服务端内置：Go 二进制内嵌 Pion WebRTC 与固定版本 scrcpy-server v5.2（含 Apache-2.0 许可证），首次实时会话按 profile 的 ADB 配置推送并启动设备端服务、管理 reverse/forward 隧道与进程，不依赖外部 ScrcpyOverWebRTC 或 `agentd/run.sh`；帧队列有界，默认使用快照模式，Docker 需发布 UDP 50000（或配置端口）。
- 参考数据（materials/operator-materials/material-formulas/penguin-drop-data）由服务端按需从在线上游拉取、在内存转换并缓存到 `<LA_PLUMA_DATA_DIR>/cache/reference/`，镜像不内置也无需部署侧准备文件，仓库不提供独立抓取脚本；上游基址可用 `LA_PLUMA_GAMEDATA_BASE_URL` 与 `LA_PLUMA_PENGUIN_BASE_URL` 改写为镜像或自建代理，可在设置页「组件更新」手动刷新或由 admin 调用 `POST /api/maintenance/reference/refresh`。活动表 `StageActivityV2.json` 由服务端从 MAA 活动表地址拉取并缓存，本地预置文件仍可覆盖，在线来源可用 `LA_PLUMA_ACTIVITY_URL` 改写。

## 发布前验收与 soak

正式发布前由发布负责人确认：

1. `pnpm verify`、Go 命令（`gofmt -l packages/maa-go apps/server`、`golangci-lint run ./apps/server/... ./packages/maa-go/...`、binding/server build & vet、`go run ./apps/server/cmd/archcheck`）全通过；工作树干净，无 `_test.go`/临时脚本入库。
2. 浏览器人工走查全部页面（概览/日常/作业/肉鸽/养成/数据/日志/配置）与主题/断点，覆盖快照预览、设置保存、通知测试、队列/计划与导出；确认无 CSP/console 错误。
3. 真机矩阵按当前发布范围执行并留存证据：连接/截图、StartUp、Fight、日常流程、立即停止与 `afterCombat`、断连重连、Core 崩溃/重启、预览并发、Core/资源在线更新成功/失败/并发拒绝、旧数据迁移与回滚演练；真实设备链路不能由浏览器或临时脚本替代。
4. 72 小时 soak：使用真实 Core/资源与目标设备，启动 Go 服务（容器或二进制）连续运行 72 小时，开启代表性日常/定时/计划链与周期截图/日志读取，并每小时记录 `/health`、`/readiness`、进程内存/文件描述符、数据目录与日志体积、活动 Run 状态；过程中按计划做一次 kill/重启恢复演练、一次备份恢复与一次在线资源更新（如适用）。soak 期间不得用加速时钟/缩短 sleep 冒充时长；记录实际起止时间、镜像 digest、Core 版本、资源 SHA、设备/模拟器与发现的缺陷。失败/重启须保留日志与恢复结论。
5. 迁移/回滚演练真实数据副本，确认旧镜像可读旧数据、pre-migration 备份可用、RPO/回滚窗口写入发布说明；恢复模式（`--recover` 与 crash-loop 3 次）可用。

soak 与真机证据属于发布记录，不放仓库 `testdata/`；仓库文档只描述可复现步骤与当前约束。无法完成真实设备/外部凭据链路时在发布说明中明确未验证项，不声称已通过。

## 运行数据与回滚

- 性能采样结果默认写入 Git 忽略的 `apps/web/test-results/performance/`；长期文档只描述采样方法与指标限制，不能把某次基准数据当作未来版本的持续保证。
- 回滚服务端前必须确认目标版本能读取当前数据格式；新 Go 服务使用 `<LA_PLUMA_DATA_DIR>/state.db` 与只读旧 JSON，回滚到旧 Node 镜像需停新服务并按[迁移手册](../guides/migration.md)恢复 pre-migration 备份；不可回滚点与 RPO 写入发布说明。
- 回滚前端前应确认正在执行的 Run、持久化身份与外部设备占用；不得清空服务端 Run 记录或因为旧页面没有新字段就重提执行。
- 真实设备联调依赖 MaaCore 及资源、ADB；临时复现与浏览器核对不能证明设备侧可用。
