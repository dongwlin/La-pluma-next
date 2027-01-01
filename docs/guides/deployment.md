# 部署指南

## Docker 部署

推荐使用 GHCR 预构建镜像。镜像内包含静态编译的 Go 服务端（内嵌完整前端构建产物）、`adb`、`git`、`curl` 与 ca-certificates，运行镜像基于 Debian slim/glibc，不包含 MaaCore；MaaCore 与游戏资源通过数据卷挂载或维护任务安装。

```bash
docker pull ghcr.io/dongwlin/la-pluma-next:latest

docker run -d \
  --name la-pluma-next \
  -p 3055:3000 \
  -p 50000:50000/udp \
  -v /path/to/data:/app/server/data \
  -v /path/to/config:/app/config/maa \
  -v /path/to/maacore:/app/data/maa \
  -v /path/to/maa-state:/app/state/maa \
  -e LA_PLUMA_HOST=0.0.0.0 \
  -e ADB_ADDRESS=192.168.x.x:5555 \
  -e PUID=$(id -u) \
  -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest
```

容器默认只监听回环地址；通过 Docker 端口映射访问时设置 `LA_PLUMA_HOST=0.0.0.0`，未配置任何 token 时无需访问令牌即可直接访问。示例默认发布 `3055/tcp` 与 `50000/udp` 到宿主机所有网络接口，局域网设备可直接访问，建议按需配合防火墙限制来源。需要保护 API 时可配置 `LA_PLUMA_TOKEN`（或 `LA_PLUMA_TOKENS`/`LA_PLUMA_TOKEN_FILE`）：配置后首次打开 WebUI 会显示访问令牌输入门控，输入正确 token 后进入控制台，并可在“配置 → 访问令牌”区块清除或更换 token。实时预览的 WebRTC 媒体流需要发布 UDP 50000（或自定义 `LA_PLUMA_PREVIEW_UDP_PORT` 并同步映射）；服务端默认只接受浏览器请求 Host 的 IPv4 字面量（含 `localhost`）作为 ICE 候选，域名访问需配置 `LA_PLUMA_PREVIEW_ADVERTISED_HOST`，反向代理与端口映射仍需保留原始 Host。

### 首次安装 MaaCore 与资源

镜像不内置 Core 与资源。空数据卷启动时服务仍会提供 Web 与配置 API，`/readiness` 保持 503 并打印安装提示；控制面启动后会后台自动对账并按需重试。安装命令与运行容器共用同一组挂载和 `PUID`/`PGID`：

```bash
# Core 安装目录必须为空或不存在；--sha256 可选，--channel 可选 stable/beta/alpha
docker run --rm \
  -v /path/to/maacore:/app/data/maa \
  -v /path/to/maa-state:/app/state/maa \
  -e PUID=$(id -u) -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest \
  lpn-server core install --version v6.22.0 --dir /app/data/maa

# 需要单独替换/更新资源时；--source 支持 git、local、mirrorchyan
docker run --rm \
  -v /path/to/maacore:/app/data/maa \
  -e PUID=$(id -u) -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest \
  lpn-server resource install --dir /app/data/maa --force \
  --source git --url https://github.com/MaaAssistantArknights/MaaResource.git

# 验证符号、加载与版本
docker run --rm \
  -v /path/to/maacore:/app/data/maa \
  ghcr.io/dongwlin/la-pluma-next:latest \
  lpn-server core verify --dir /app/data/maa --resource /app/data/maa
```

`--source local` 的 `--path` 必须是容器内可见路径，先挂载到容器；`--source mirrorchyan` 用 `--cdk` 或 `--cdk-env NAME` 传入凭据。Core/资源更新在服务运行中可通过“配置 → 组件更新”或 `POST /api/maintenance/core-update`、`/api/maintenance/resource-update` 触发；成功写入版本目录与 active 指针后在进程内卸载旧库并加载新版本，失败保留旧版本与旧指针或进入 Core 不可用降级态，不退出进程。

### 运行身份与挂载点

镜像以 root 启动，仅在入口脚本修正挂载卷属主，随后用 `setpriv` 降权；`lpn-server` 与安装命令始终以 `PUID:PGID` 运行。把 `PUID`/`PGID` 设为宿主机负责这些目录的用户（`id -u` / `id -g`），bind mount 即可正常读写；默认 `1000:1000`。

可变状态目录固定如下，均位于 `/app` 下：

| 用途 | 容器内路径 | 说明 |
| --- | --- | --- |
| 应用数据 | `/app/server/data` | `state.db`、迁移备份/报告、`logs/`、`results/`、`quarantine/`、`profiles/` 与 `user-configs/`（旧数据/账户文件）、`cache/`（在线拉取的参考数据与活动表缓存）、`copilot-imports/`，以及在线更新的 `core-versions/`、`resource-versions/` 与 `core-active.json`/`resource-active.json` |
| MAA 配置 | `/app/config/maa` | 旧 profile TOML（只读迁移输入）、基建排班 JSON、旧 `cli.toml`（只读迁移输入） |
| MAA 文件 | `/app/data/maa` | MaaCore 动态库与基础 `resource/`；默认 `LA_PLUMA_CORE_DIR`/`LA_PLUMA_RESOURCE_DIR` |
| MAA 状态 | `/app/state/maa` | 既有状态目录挂载点；服务端当前不对其做业务数据定位 |

`MAA_CONFIG_DIR`、`MAA_DATA_DIR`、`MAA_STATE_DIR`、`LA_PLUMA_DATA_DIR`、`LA_PLUMA_PREVIEW_UDP_PORT` 与 `HOME` 由镜像预设；覆盖时必须保证目标目录对 `PUID` 可写。镜像内嵌固定版本 scrcpy-server v5.2，同时在 `/usr/share/doc/lpn/LICENSE-scrcpy.txt` 保留其 Apache-2.0 许可证。Docker Compose 的主路径是 bind mount（`./docker-data/*`）；named volume 也可使用，但首次创建时入口脚本会修正属主。

### 从旧挂载点升级

旧镜像把可变状态放在 `/root` 下并以 root 运行。新镜像不再读取 `/root`，入口脚本检测到旧目录存在内容时会拒绝启动并打印迁移映射，避免在空目录上启动后被误认为配置丢失：

1. 停止并备份旧容器与 `docker-data`（或对应的宿主机目录）。
2. 按上表移动目录：`/root/.config/maa` → `/app/config/maa`、`/root/.local/share/maa` → `/app/data/maa`、`/root/.local/state/maa` → `/app/state/maa`；`/app/server/data` 路径不变。旧 `/root/ScrcpyOverWebRTC` 与 `/app/data/webrtc` 不再使用，可按[迁移手册](migration.md#旧实时预览组件迁移)核对后清理。
3. 更新 compose 或 `docker run` 挂载点，去掉 `/app/data/webrtc` 挂载并补上 UDP 50000 端口映射、`PUID`/`PGID` 与 `LA_PLUMA_HOST`；保留旧数据目录内容，不要删除。
4. 先运行 `core verify`；启动新镜像，首次启动自动执行 SQLite 迁移并在数据目录生成 `migration-report.json` 与 pre-migration 备份。切换与回滚步骤见[迁移、回滚与恢复](migration.md)。

`docker-data` 是宿主机目录，用 `mv` 或重新指定挂载源即可；若沿用旧命名卷，先复制卷内容到新挂载点再切换。

首次发布后需在 GitHub Package settings 把镜像设为 Public；保持私有则拉取前先 `docker login ghcr.io`。`latest` 跟随最近正式版本，预发布和 `main` 推送不更新；可用完整版本标签（如 `0.0.22`），同时提供 amd64 与 arm64。镜像标签可覆盖，需要固定内容时用 digest。

### 环境变量

`apps/server` 只从环境变量读取部署配置；所有 `LA_PLUMA_*`、`MAA_*`、`ADB_*` 前缀是既有部署契约。目录、Core/资源/资产/预览与 HTTPS 路径及 `core`/`resource` CLI 的相对路径按服务端工作目录归一为绝对路径。常用变量：

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `PORT` | HTTP 监听端口；必须为 1–65535 整数，否则拒绝启动 | `3000` |
| `LA_PLUMA_HOST` | 监听地址；非回环地址也可在没有 token 时启动 | `127.0.0.1` |
| `LA_PLUMA_BASE_PATH` | 前端壳挂载路径，需与构建时 `VITE_BASE_PATH` 一致；API、探针与资产仍在根路径 | `/`（镜像按构建参数写入） |
| `LA_PLUMA_DATA_DIR` | 应用数据根目录，包含 `state.db`、日志、备份 | `data`（镜像 `/app/server/data`） |
| `LA_PLUMA_CORE_DIR` | MaaCore 动态库目录或文件；未设置时取 `MAA_DATA_DIR` | 空，回退 `MAA_DATA_DIR` |
| `LA_PLUMA_RESOURCE_DIR` | 资源根目录（含 `resource/`）；未设置时跟随 Core 目录 | 空，回退 Core 目录 |
| `MAA_CONFIG_DIR` | MAA 配置目录（旧 profile TOML、基建排班） | 空（平台默认） |
| `MAA_DATA_DIR` | MAA 数据/资源目录 | XDG/Linux `~/.local/share/maa` |
| `MAA_STATE_DIR` | MAA 状态目录；仅保留环境变量读取与挂载约定，无平台默认解析 | 空 |
| `MAA_CLIENT_TYPE` | 默认客户端类型 | `Official` |
| `ADB_PATH` | ADB 可执行文件路径；命令名/相对路径会解析为绝对路径，PlayCover 忽略且不要求本机 ADB | Linux `/usr/bin/adb`，macOS `/opt/homebrew/bin/adb`，Windows `adb.exe`（从 PATH 解析） |
| `ADB_ADDRESS` | 默认 ADB 设备地址 | `127.0.0.1:16384` |
| `LA_PLUMA_TOKEN` | 可选：单 admin token；设置后 `/api/*` 要求 Bearer 鉴权 | 空（无 token 开放访问） |
| `LA_PLUMA_TOKENS` | 可选：多 token JSON：`{"tokens":[{"id","token","role"}]}`；与其它 token 变量互斥 | 空 |
| `LA_PLUMA_TOKEN_FILE` | 可选：多 token JSON 文件路径；与其它 token 变量互斥 | 空 |
| `LA_PLUMA_CORS_ORIGINS` | 显式 CORS 允许来源列表（逗号分隔）；默认不挂 CORS，不承担鉴权 | 空 |
| `LA_PLUMA_HTTPS_CERT_PATH` / `LA_PLUMA_HTTPS_KEY_PATH` | HTTPS 证书与私钥，必须同时设置 | 空（HTTP） |
| `LA_PLUMA_PREVIEW_UDP_PORT` | 内置实时预览 Pion WebRTC 的固定 UDP 媒体端口；Docker 需映射同一端口，修改后同步 compose/反向代理 | `50000` |
| `LA_PLUMA_PREVIEW_ADVERTISED_HOST` | 实时预览 ICE 候选主机，支持 IPv4 或域名；未设置时请求 Host 必须是 IPv4 字面量（或 `localhost`） | 空（仅接受请求 Host 的 IPv4 字面量） |
| `LA_PLUMA_WEBRTC_DIR` / `_PORT` / `_USERNAME` / `_PASSWORD` / `_HOST_IP` | 旧外部 ScrcpyOverWebRTC 变量，已不再使用；设置时启动日志提示清理，迁移见[迁移手册](migration.md#旧实时预览组件迁移) | 忽略 |
| `LA_PLUMA_GAME_ASSET_DIR` | 本地图标/头像根目录（`item/`、`avatar/`） | 空，读资源 `template` |
| `LA_PLUMA_PRTS_BASE_URL` | PRTS 作业搜索基地址 | `https://prts.maa.plus` |
| `LA_PLUMA_ACTIVITY_URL` | 活动表在线来源 URL；本地 `StageActivityV2.json` 存在时仍优先读取本地 | `https://api.maa.plus/MaaAssistantArknights/api/gui/StageActivityV2.json` |
| `LA_PLUMA_GAMEDATA_BASE_URL` | GameData 参考数据上游基址（`character_table.json`、`item_table.json`、`building_data.json`）；支持镜像或自建代理 | `https://raw.githubusercontent.com/Kengxxiao/ArknightsGameData/master/zh_CN/gamedata/excel` |
| `LA_PLUMA_PENGUIN_BASE_URL` | 企鹅物流 API v2 基址（`stages`、`zones`、`result/matrix`） | `https://penguin-stats.io/PenguinStats/api/v2` |
| 旧数据重定向变量 | `LA_PLUMA_AGENT_RUN_STORE`、`LA_PLUMA_DROP_RECORDS_DIR`、`LA_PLUMA_TRAINING_DATA_DIR`、`LA_PLUMA_COPILOT_PROGRESS_STORE`、`LA_PLUMA_MAA_LOCK_FILE` | 旧数据根下默认文件 |
| `PUID` / `PGID` | 入口脚本降权后的运行用户/组，须与宿主机挂载目录属主一致 | `1000` / `1000` |

注意：`DOCKER_ENV`、`LA_PLUMA_MAINTENANCE_TIMEOUT_MS`、WebRTC 超时/归档变量等旧变量已删除；`MAA_CONFIG_DIR` / `MAA_DATA_DIR` 仍保留用于目录定位和旧数据迁移，`MAA_STATE_DIR` 仅保留环境变量读取与挂载兼容。

### 存活、就绪与恢复模式

- `/health` 只表示进程在应答，返回 `{"status":"ok"}`，`Cache-Control: no-store`，不受 token 约束。
- `/readiness` 要求服务已监听、Core 可用且设备已完成对账（`idle`），满足时 200 `{"status":"ready"}`；启动后后台自动对账并每 5 秒重试，启动初始化、Core 未安装/损坏、设备尚未对账、服务关闭中或迁移失败时 503 `{"status":"not_ready"}`，同样 `no-store`。设备离线不会主动翻转已验证的对账状态；核心会话故障会令设备回到 `unknown` 并关闭调度触发与 readiness，Run 创建不依赖手动对账。
- 反向代理与编排应把 `/readiness` 用于摘流量，不要用它重启容器：优雅关闭期间 `/health` 仍应答，服务在等待 Run 落盘。
- 迁移失败写入 `recovery-state.json`；其他启动失败记录 `startup-state.json`，连续 3 次启动未成功后进程只绑定回环并提供静态恢复页，展示错误码、失败步骤、最近错误、备份与迁移报告路径。人工恢复页可用 `lpn-server --recover` 启动；修复后删除 `startup-state.json` 再重启。恢复页不提供业务 API，不碰设备。
- 详细备份、恢复与回滚流程见[迁移、回滚与恢复](migration.md)。

### PWA、HTTPS 与实时预览

PWA 的 Service Worker 只在 HTTPS 或浏览器认可的本机 `localhost` 安全上下文启用。生产构建在本机 `http://localhost:*` 打开时可安装；手机通过 `http://192.168.x.x:*` 访问不能安装。Vite 开发模式不注册 Service Worker。`index.html`、`sw.js`、manifest 以 `no-cache` 返回，hashed assets `immutable`；严格 CSP 随 index 动态生成脚本/样式 hash 并保留 `frame-ancestors 'none'`。PWA 使用 `autoUpdate`；同镜像发布且 `index.html`/`sw.js` no-cache 缓解旧 bundle 打新 API 的已知一次性限制。

直接使用可信证书启动 HTTPS：

```bash
VITE_BASE_PATH=/ pnpm build

LA_PLUMA_DATA_DIR=$PWD/data \
LA_PLUMA_CORE_DIR=/path/to/maa \
LA_PLUMA_RESOURCE_DIR=/path/to/maa \
LA_PLUMA_HTTPS_CERT_PATH=/path/to/fullchain.pem \
LA_PLUMA_HTTPS_KEY_PATH=/path/to/privkey.pem \
pnpm start
```

Docker 部署时把证书只读挂载到容器并同时设置两个变量，例如 `-v /path/to/certs:/app/certs:ro -e LA_PLUMA_HTTPS_CERT_PATH=/app/certs/fullchain.pem -e LA_PLUMA_HTTPS_KEY_PATH=/app/certs/privkey.pem`。证书必须受访问设备信任并覆盖实际域名或 IP；仅在浏览器临时忽略自签名警告不能可靠满足 PWA 安装要求。

实时预览默认走服务端快照：服务端按配置间隔（默认 10 秒，设置页可调 1–60 秒）缓存 active profile 的最新截图，其他 profile 在请求时按需抓取并缓存。实时模式由服务端内置实现：浏览器通过同源会话接口发起 WebRTC 连接，服务端按 profile 的 ADB 配置向设备部署并启动内嵌 scrcpy-server v5.2，管理隧道与进程生命周期，会话关闭或断连超时后清理。不再需要配置 `LA_PLUMA_WEBRTC_DIR`、启动外部信令服务、准备 `agentd/run.sh` 或设置上游账号密码；旧 `LA_PLUMA_WEBRTC_*` 变量会被忽略并在启动日志提示清理。媒体经固定 UDP 端口（默认 50000）传输；Docker 需发布该 UDP 端口，反向代理需保留原始 Host，域名访问需配置 `LA_PLUMA_PREVIEW_ADVERTISED_HOST`，移动端/局域网访问需发布 `50000:50000/udp` 并建议按需限制来源。预览启停不参与设备占用判定；Web 不提供安装/升级预览组件的端点。

反向代理终止 TLS 时，需要把 `/api`、`/health`、`/readiness` 与 `/game-assets` 一并转发，并为实时预览发布 UDP 50000（或配置的端口）且保留原始 `Host`（或设置 `LA_PLUMA_PREVIEW_ADVERTISED_HOST`）；旧 `/webrtc-signaling/*` 已移除并返回 problem+json 404。`/game-assets` 提供只读图标/头像，同源可访问且声明 `Cross-Origin-Resource-Policy: same-origin`。

### 跨域与访问来源

- 默认不挂 CORS；只有设置 `LA_PLUMA_CORS_ORIGINS` 才启用 allowlist，且不返回 credentials。CORS 不构成鉴权边界。
- 配置 token 后，`/api` 使用 `Authorization: Bearer <token>` 单方案，按操作声明 `admin`/`execute`/`read` 角色；常量时间比较，失败返回 401 `auth.unauthorized` 并带 `WWW-Authenticate: Bearer`。认证失败直接返回，不进入按来源限流；已鉴权请求受每来源限流。
- token 是可选保护：未配置任何 token 时不校验令牌，所有来源（含端口映射、局域网 IP、反向代理 Host 与带 `Forwarded`/`X-Forwarded-For`/`X-Real-IP` 的请求）均按本地管理员访问；配置 `LA_PLUMA_TOKEN`（或 `LA_PLUMA_TOKENS`/`LA_PLUMA_TOKEN_FILE`）后按上述 Bearer 与角色规则鉴权。
- `/api` 响应统一 `Cache-Control: no-store`；错误为 `application/problem+json`。

### 子路径部署

```bash
VITE_BASE_PATH=/la-pluma-next/ pnpm build
LA_PLUMA_BASE_PATH=/la-pluma-next/ pnpm start

docker build --build-arg VITE_BASE_PATH=/la-pluma-next/ -t la-pluma-next:local .
```

镜像构建时把 `VITE_BASE_PATH` 同时写入内嵌产物的资源前缀与运行时 `LA_PLUMA_BASE_PATH`，子路径变体与根路径共享镜像代码。反向代理应保留 `/la-pluma-next/` 前缀转发前端壳，同时继续同源转发根路径 `/api`、`/health`、`/readiness` 与 `/game-assets`（这些路径不随 base path 偏移）并转发实时预览 UDP 端口；`/` 在子路径模式下返回 problem+json 404，不提供应用壳。

### Docker Compose

```bash
git clone https://github.com/dongwlin/La-pluma-next.git
cd La-pluma-next

cp .env.example .env
nano .env
docker compose up -d
docker compose logs -f
```

Compose 默认发布 `3055:3000` 与 `50000:50000/udp` 到宿主机所有网络接口，容器内设置 `LA_PLUMA_HOST=0.0.0.0`；`LA_PLUMA_TOKEN` 为可选保护，建议按需配合防火墙限制来源；`restart: unless-stopped` 用于进程异常退出，`stop_grace_period: 45s` 留给 Run 落盘；Core/资源维护更新在进程内重载，不依赖容器重启。持久化 bind mount 为 `./docker-data/server`、`./docker-data/maa-config`、`./docker-data/maa-core`、`./docker-data/maa-state`；旧的 `./docker-data/webrtc` 不再使用，可按迁移手册清理。

本地构建镜像时注释 compose 的 `image:`、取消 `build:`，执行 `docker compose up -d --build`；国内网络可传 `--build-arg NPM_REGISTRY=https://registry.npmmirror.com`。`NPM_REGISTRY` 只影响构建时依赖下载，不写入运行环境。ADB 连接在 WebUI 的“配置 → 连接”中填写地址后执行设备对账与连接。

### 参考数据与运行数据

镜像只包含程序与前端，不包含游戏参考数据：`materials.json`、`material-formulas.json`、`operator-materials.json`、`penguin-drop-data.json` 都不随仓库或镜像发布，也不需要部署侧手动放入或挂载。服务端首次读取时按需从 GameData 与企鹅物流上游拉取原始数据、在内存中转换并原子缓存到数据卷 `<LA_PLUMA_DATA_DIR>/cache/reference/`；缓存默认 24 小时，缺失或过期时刷新，上游失败时保留旧缓存并进入短暂退避，上游不可用且无缓存时养成与掉落相关页面维持空状态或提示，不伪造内置数据。需要立即更新时可在设置页「组件更新」的「参考数据」行点击「刷新」，或由 admin 调用 `POST /api/maintenance/reference/refresh`；`GET /api/maintenance/diagnostics` 的 `referenceData` 字段返回两组状态与上次更新时间。上游基址可分别用 `LA_PLUMA_GAMEDATA_BASE_URL` 与 `LA_PLUMA_PENGUIN_BASE_URL` 覆盖为镜像或自建代理。活动表 `StageActivityV2.json` 由服务端自动在线获取并缓存到数据卷 `cache/StageActivityV2.json`，无需部署侧预置；若在 `LA_PLUMA_DATA_DIR`、`reference/` 或资源目录放置本地 `StageActivityV2.json`，则优先读取本地覆盖，在线刷新失败时保留旧缓存并显示过期状态。

`state.db`、`migration-report.json`、日志、结果外置文件、配置快照和识别数据属于运行数据，只应通过数据卷持久化和备份；不要把用户运行数据打进自定义镜像。默认支持 `linux/amd64` 与 `linux/arm64`；镜像 CI 在两个原生 runner 上构建并运行启动检查。

### 发布前 soak 与检查

镜像构建检查见[工作流说明](../../.github/workflows/README.md)。正式发布前按[维护说明](../development/maintaining.md#发布前验收与-soak)执行长稳观察，并保留 Core 版本、资源 SHA、设备/模拟器、镜像 digest、验收时间与产物哈希；临时脚本与日志不入库。
