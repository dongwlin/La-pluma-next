# 设备预览

本域维护跨页共享设备画面的前端会话，以及服务端同源信令网关、预览服务与运行时安装。真实设备、ScrcpyOverWebRTC 实机画面与移动端手势不在仓库自动验证范围内，设备侧行为以实机联调为准。

## 入口与布局

| 形态 | 使用页面 | 组件 |
| --- | --- | --- |
| `standard` 主列 + 设备列 | 日志、数据、养成、作业 | `DeviceMonitorLayout` + `DeviceMonitorPanel` |
| `workbench` 流程/配置/支撑列 | 自动化 | 同上，monitor 在 support 列顶部 |
| `mode` 模式导航 + 内容 + 设备列 | 肉鸽 | 同上 |
| 概览设备卡片 | 总览 | `DashboardPreviewEntry` |

`DeviceMonitorLayout` 输出 `data-device-monitor-layout` 与 `data-monitor-area`；`data-region="monitor"` 只由 `DeviceMonitorPanel` 的卡片输出，每个页面恰好一个。自动化与作业在配置读取中或失败时仍渲染布局，`ConfigLoadCard` 放主列，设备画面不因配置门禁消失。`standard` 在 `1360px` 及以上用主列 + monitor + support 三列，小于该宽度纵向排列。

## 前端会话与生命周期

`PreviewSessionProvider` 位于页面 `Activity` 边界之外，是预览会话的唯一所有者：

- `usePreviewSession` 只把共享 `MediaStream` 绑定到当前可见页面的 `<video>`；切页解除绑定并保留最后一帧作为新页面的占位，连接、截图与基础设施操作不重建。设备画面静止时上游不产生新帧，新绑定的视频元素要等到下一次帧输出才会绘制，占位避免这段时间显示黑屏。
- `usePreviewSnapshot` 消费共享截图状态；`usePreviewInfrastructureView` 消费服务、Agent 与组件状态。
- `useScrcpyWebRTC` 持有信令、`RTCPeerConnection`、输入通道与触控发送；触控映射、指针捕获与全屏 Dialog 由共享画面自身处理。
- `usePreviewStore` 以 `preview-storage` version 3 持久化 `mode`、`quality`、`customFps`、`customMaxSize`、`customBitrateMbps`；v2 的 `fps`/`maxSize`/`bitrateMbps` 与 v1 的 `autoStart` 兼容读取，旧值迁入自定义字段；多标签页只在刷新后收敛。
- 信令凭据：每次登录信令服务前先删除旧 `scrcpy_webrtc_auth_token`，成功后只保存本次返回的有效凭据；失败清理同样删除凭据，不复用旧 token。

| 事件 | 行为 |
| --- | --- |
| Activity 隐藏（切页） | 解除当前视频绑定并截留最后一帧；连接、截图与基础设施操作保持 |
| Activity 恢复 | 复用同一流，先显示截留帧，直到新视频元素渲染首帧；不重启服务、不重连 |
| 文档隐藏（live 已开始信令/WebRTC，含建立中） | 进入 180s 缓冲；期间恢复继续用同一连接，超时才释放并在可见时重连 |
| 文档隐藏（`startWebrtc` 尚未返回） | 立即中止启动，不保留半开连接 |
| 文档隐藏（snapshot） | 立即暂停截图；恢复可见时立即重拍 |
| 真正卸载 Provider | 立即释放连接与截图资源；不改变 Run 身份或设备任务 |

## 状态模型

`model/previewStatus.ts` 把模式、可见性、可用性、live transport、快照与基础设施错误收敛为一个状态：

| 优先级 | 条件 | `phase` | 默认文案 | `tone` |
| --- | --- | --- | --- | --- |
| 1 | `mode==='off'` | `off` | 预览已关闭 | neutral |
| 2 | 文档隐藏且模式非 off | `paused` | 后台已暂停 | neutral |
| 3 | 自动化服务不可用 | `unavailable` | 自动化服务不可用 | warning |
| 4 | live + 启动/信令错误 | `live-error` | 实时预览失败 | danger |
| 5 | live + `connected` | `live-connected` | 实时画面 | success |
| 6 | live + `disconnected` | `live-disconnected` | 实时预览已断开 | warning |
| 7 | live 其余（idle/connecting/signaling/waiting_offer/connecting_webrtc） | `live-connecting` | 正在连接实时画面 | info |
| 8 | snapshot + 有旧帧 + 截图错误 | `snapshot-stale` | 画面快照更新失败 | danger |
| 9 | snapshot + 截图错误 | `snapshot-error` | 画面快照失败 | danger |
| 10 | snapshot + 有帧 | `snapshot-ready` | 画面快照 · 10s | info |
| 11 | snapshot 其余 | `snapshot-loading` | 正在获取快照 | info |

错误同一时刻只显示一个，优先级 live → snapshot → infrastructure；基础设施错误在 live/快照错误存在时不重复展示。`off` 不渲染 live region，只保留模式控件选中态与空态标题；其余状态文案只以 `sr-only` live region 提供，不在标题行可见展示；基础设施错误仍由空态 `role="alert"` 播报。

| 状态 | 动作 |
| --- | --- |
| `snapshot-error` / `snapshot-stale` | `snapshot.retry()` 立即重拍，保持快照模式 |
| `live-error` | `session.connect()` 刷新启动 attempt，保持 live |
| `live-disconnected` | `session.connect()` 就地重连 |
| infrastructure 错误（共享面板） | 打开预览设置模态窗；模态窗内附“刷新状态” |
| infrastructure 错误（总览） | 重新读取预览服务状态 |

有画面时错误显示在卡片顶部 `Alert`（含重试），无画面时错误留在空态（含同一动作）。快照失败保留上一帧，但标记“上次成功画面 · 可能已过期”，状态文案不再声称当前快照。除 `off` 外同一卡片只有一个 live region；不可用时已选模式选项禁用，仍可切回“关闭”。

## 预览设置模态窗

工具栏“预览设置”以 `DialogFrame` 打开，设备卡片不常显控制轨。

- **连接与服务**：服务/Agent/组件操作、断开/取消启动、重连预览、安装/重装组件；“重连预览”与“断开”同区，仅 live 模式可用。
- **画质**：流畅 360p / 高清 720p / 超清 1080p / 自定义四档，以及帧率、最长边、码率。预设按短边标注，内部以最长边 640/1280/1920 存储并作为 `max_size` 请求；最长边控件保留 640/960/1280/1600/1920。自定义独立保存一组值，选其它预设不覆盖，点“自定义”恢复；在预设上修改任一值会以该预设值打底切到自定义。首次修改画质弹一次去重 toast `preview-quality`：live 带“重连”动作，其它模式提示下次连接时生效；重连成功自动关闭。
- **连接详情**：信令、视频、触控用中文值；ICE、分辨率、FPS、码率与网络 RTT 保留原值和单位。
- 诊断指标只在模态窗打开时采样：`statsEnabled` 关闭后停止 `getStats`、清空旧值并重置基准；关闭即停止。网络 RTT 是 ICE 往返时间，不含设备输入与画面反馈。
- 按钮、工具栏与错误重试按 44×44；模式分段恢复紧凑档位（32px 高、12px 字号，粗指针 36px），单项保留 44px 宽度。关闭后焦点归还触发按钮。

默认表面扁平：分段控件用 shared `SegmentedControl`，容器 `control-surface`，选中态为品牌动作色；沉浸层按钮用扁平深色 on-media chrome，不使用 `backdrop-filter`；状态色只使用 `--success`/`--warning`/`--destructive`/`--primary`/`--tertiary-foreground`。

## 服务端：信令网关与预览运行时

浏览器不直连上游 ScrcpyOverWebRTC：连接先经应用同源的 `/webrtc-signaling` 网关，再由网关代理到回环上的上游信令服务。实现在 `webrtcSignalingGateway.ts`、`webrtcService.ts`、`webrtcRuntime.ts`。

链路：

1. 预览启停与状态经 `/api/agent` 的预览 router 进入（`agentPreviewRoutes.ts` 只映射端点，`agentPreviewController.ts` 做 HTTP 适配）；启动响应带同源协议描述 `websocket: /webrtc-signaling/connect_client?token=`。
2. 浏览器向 `POST /webrtc-signaling/api/login` 换取一次性票据。这是上游管理面唯一经应用端口暴露的部分；其余信令路径固定 JSON 404，上游管理界面、`/api` 与 `/devices` 不外露。
3. 网关持票据换得的上游 token，把只含 `connect_client` 的 WebSocket 升级代理到 `127.0.0.1:$LA_PLUMA_WEBRTC_PORT`（默认 8443）。
4. 每个升级连接登记一个 viewer 租约，连接关闭或网关关闭时释放。

预览与截图只管理预览基础设施，不参与设备自动化执行租约。网关路径固定挂在同源根路径，不随 `LA_PLUMA_BASE_PATH` 偏移；生产静态资源把信令路径列入保留路径，先于 SPA fallback。工作目录 `LA_PLUMA_WEBRTC_DIR` 默认 `$HOME/ScrcpyOverWebRTC`，信令、TURN 与设备端 Agent 日志都写在该目录。

### 一次性票据与升级代理

- 票据签发先用 `LA_PLUMA_WEBRTC_USERNAME`/`LA_PLUMA_WEBRTC_PASSWORD`（缺省沿用上游 `admin`/`admin123`，不生成不轮换）从回环登录上游换取 token；任何上游失败返回固定 503，不回显上游错误或凭据。
- 票据 TTL 15 秒、未决上限 256 张：签发前清理过期票据，满了删除最旧；响应 `{token, expiresInMs}` 且 `Cache-Control: no-store`。
- 升级校验：路径必须精确为 `<proxyPath>/connect_client`，`token` 非空，`deviceId` 可选且不超过 256 字符；不满足按 404。
- 票据一次性：消费时读取后立即删除，已用或过期一律 401。
- 透传：`Host` 改写为上游地址，丢弃 `Origin` 与 `Proxy-Authorization`（上游拒绝浏览器 Origin 检查），其余头原样；上游路径带真正的上游 token，浏览器只见代理票据。
- 上游 5 秒未接受连接返回 504，连接错误或提前关闭返回 502；viewer 登记或恢复失败返回 503。网关关闭解除 upgrade 监听、清空票据并断开全部活动 socket。
- 上游响应按 unknown 收窄：登录只接受非空字符串 token；`/devices` 兼容字符串与 `device_id`/`id` 对象条目。

### 票据签发边界

票据入口前置 `optionalApiAuth` 与 `createSignalingLoginGuard`：

- 令牌模式（`LA_PLUMA_TOKEN`）：令牌已由前置中间件把关，来源不构成额外边界，守卫只限流。
- 本地/LAN 模式（未配置令牌）只允许同源签发：无 `Origin` 的非浏览器调用视为同源；`Origin: null`、非法 URL、缺失或携带 userinfo/路径的 `Host` 一律拒绝；只比较主机名，端口与协议不参与（兼容本地开发代理与反向代理终止 TLS）。跨源返回 403 `AGENT_SIGNALING_ORIGIN_FORBIDDEN`。
- 签发频率独立于认证失败限流：每来源每 60 秒窗口 30 次，进程内固定窗口计数，键取 `req.ip`（未启用 trust proxy）；超限 429 并带 `Retry-After`。

### viewer 会话与资源所有权

- `registerWebrtcViewer(deviceId)` 为每个网关连接登记租约：带设备标识的租约取消该设备待执行的回收计时器；不带标识的旧连接按全局 viewer 保守处理，阻止任何设备自动回收。
- 最后一个 viewer 释放后按 `LA_PLUMA_WEBRTC_VIEWER_IDLE_GRACE_MS`（默认 3000ms）排队回收；Agent 刚启动先按 `LA_PLUMA_WEBRTC_VIEWER_STARTUP_GRACE_MS`（默认 15000ms）宽限。
- 回收前向上游确认：`/devices` 的 `client_count`/`clients` 显示仍有观看者时重新排队；旧版上游只返回设备 ID 字符串时仅依赖网关计数。
- 新 viewer 取消排队回收；其租约的 `ready` 在建立上游连接前先确认（必要时恢复）设备端 Agent。恢复只覆盖 idle 自动回收：升级或显式停止会清空空闲停止记录，此时恢复预览的唯一入口是显式 `startWebrtc`。自动回收只停止匹配的设备，不关闭信令与 TURN 服务。
- 状态快照的 `ownership` 按 `managed`（本实例启动并登记）、`external`（启动前已存在或其它实例的资源）、`none`（未运行）标注 server、turn 与 agent；停止响应的 `released` 列出实际释放的 `server`、`turn`、`agent-deployment`、`device-agent`。停止只释放本实例拥有所有权的资源。

### 启停与进程所有权

- 安装、启动、停止全部经 `enqueueLifecycle` 串行；关闭开始（`closeRequested` 或 draining）后，排队与在途步骤以 `WEBRTC_PREVIEW_CLOSED` 结束，不再派生资源。
- `startWebrtcServer`：上游可达直接返回状态；否则先确保本地 TURN 监听，再以 `-host 0.0.0.0 -port 8443 -assets … -ice_servers … -tls=false` 启动二进制并等待 HTTP 就绪（默认 15s）。
- 受管 TURN：端口已被监听记为 external、不再启动；否则探测 `LA_PLUMA_WEBRTC_TURN_SERVER_PATH` 或常见安装位置启动 `turnserver`（无 TLS/DTLS，固定账号），默认 5s 内等待监听。ICE 列表优先 `LA_PLUMA_WEBRTC_ICE_SERVERS`，否则由 `turn:`/`stun:` 指向宿主 IPv4 拼出。
- `startWebrtcAgent`：等待服务就绪与鉴权 `/devices`；同设备 Agent 已在运行时只重新登记所有权（新 generation）；否则按需 `adb connect`、等待设备就绪（offline/unauthorized/no_permissions 各有具名错误码）、停止上一所有者的设备端 Agent，再经 `agentd/run.sh` 启动并等待设备出现在 `/devices` 且 `cloudphone-agent` 进程存在（默认 20s）。失败时终止部署子进程并清理设备端进程。
- 进程所有权：只终止本实例 spawn 的子进程；先杀进程组，SIGTERM 后 500ms 宽限仍存活再 SIGKILL。所有就绪等待有显式时限与可注入轮询，失败抛具名错误码。
- 组合入口 `startWebrtc` 在同一队列内先确保信令服务就绪，再启动设备端 Agent，最后生成状态快照；信令就绪后不提前采样尚未部署的设备进程。`stopWebrtc` 依次停止 Agent 与服务，汇总去重后的 `released`。自动回收以“设备标识 + Agent 代次”匹配，只回收登记时的那一代。

### 发布包、平台与安装升级

- 平台二进制仅支持 linux/darwin × amd64/arm64，路径 `bin/<platform>_<arch>/webrtc-signaling`；其余组合抛 `WEBRTC_UNSUPPORTED_PLATFORM`。
- 宿主地址：`LA_PLUMA_WEBRTC_HOST_IP` 显式覆盖且必须是 IPv4；否则优先选与设备地址同网段的非内部 IPv4 网卡，再排除 docker/br-/veth/virbr/waydroid 取第一个 LAN 地址，最后回退 `127.0.0.1`。
- 发布包固定 `cloudphone-v0.4.3.zip` 与 SHA-256 常量（`RELEASE_VERSION`/`RELEASE_SHA256`）。
- `installWebrtc` 先按运行资源与版本标记决定动作：带 `build.sh` 的源码 checkout 永不下载发布包，资源齐备即跳过、缺失走构建；发布包安装要求二进制、assets 与 `agentd/run.sh` 齐备且版本标记等于固定版本才跳过。只要存在任一旧资源且未达标，一律按升级覆盖处理——资源不完整不等于全新安装。
- 发布包下载或读取 zip 并按固定 SHA-256 校验（本地 `LA_PLUMA_WEBRTC_ARCHIVE` 同样校验），解压产物先经布局校验（平台二进制、静态资源入口与 `agentd/run.sh` 必须真实存在），通过后才停止受管预览资源并落位；落位只复制 `bin`、`assets`、`agentd`，保留既有 checkout 与持久数据，临时目录总是清理，缺 `unzip` 给出明确错误。
- 源码 checkout 构建非零退出抛 `WEBRTC_BUILD_FAILED` 并附输出尾部 4000 字符；构建后仍缺资源抛 `WEBRTC_BUILD_OUTPUT_MISSING`；构建分支不写版本标记。
- 升级：下载、校验与布局校验通过后先停止本实例受管预览资源，再事务性切换目录：既有运行时目录 rename 到运行目录内 `.la-pluma-upgrade-backup/`（同文件系统，原子），新布局就位并把既有 `agentd/run.sh` 回填为 `run.sh.before-upgrade-<旧版本|unknown>`，最后清理备份；`la-pluma-webrtc-server/` 等运行数据不在切换范围。成功后写版本标记 `la-pluma-runtime.json`，状态快照的 `runtimeVersion` 报告当前标记版本。失败发生在替换前则既有安装原样保留；切换中途失败回滚为升级前布局，版本标记只在成功后写入。
- 回退旧版本需恢复 `agentd/run.sh` 备份并重装旧发布包；设备端 Agent 的内置到期问题按上游官方方案处理。
- 设备端 Agent 不随安装自动重部署，viewer 恢复也不是升级后的恢复入口：升级释放受管资源会清空空闲停止记录并停止受管信令服务，viewer 票据签发失败，恢复预览的唯一入口是显式 `startWebrtc`。回退旧版本需恢复 `agentd/run.sh` 备份并重装旧发布包。

### 关闭与排障

- 预览关闭步骤以 `webrtc-preview` 注册到运行时生命周期；整体关闭顺序见[服务端运行时与持久化](../../architecture/backend-runtime.md#启动就绪与关闭)。
- HTTP 传输步骤拥有信令网关关闭：`signalingGateway.close()` 断开观看连接并清空票据后，再停止接受连接并排空在途响应。
- 预览关闭置关闭标记并 abort 在途等待、取消 viewer 回收计时器、终止本实例的信令/TURN/Agent 部署/构建子进程，等待启动队列排空后兜底 SIGKILL，不留孤儿进程；不通过 ADB 清理设备端 Agent，也不触碰没有所有权记录的外部资源。
- 日志在 `LA_PLUMA_WEBRTC_DIR` 下：`la-pluma-webrtc-server.log`、`la-pluma-webrtc-agent.log`、`la-pluma-webrtc-turn.log`。
- 票据入口 503 表示网关登录上游失败：两侧凭据必须来自同一组显式或默认值，只改一侧不会回退默认值。
- 状态快照的 `ownership` 区分 managed/external/none；`iceServers` 为空表示未设置自定义列表且本地 TURN 未监听；快照同时给出 `url`（127.0.0.1）、`lanUrl`（宿主 IPv4）与 `installed`/`built`。
- 具名错误码对应阶段：启动等待 `WEBRTC_SERVER_START_TIMEOUT`/`WEBRTC_TURN_START_TIMEOUT`/`WEBRTC_DEVICES_API_TIMEOUT`/`WEBRTC_AGENT_START_TIMEOUT`/`WEBRTC_AGENT_STOP_TIMEOUT`；ADB 链路 `WEBRTC_ADB_NOT_FOUND`、`WEBRTC_ADB_READY_TIMEOUT`、`WEBRTC_ADB_DEVICE_OFFLINE`/`_UNAUTHORIZED`/`_FORBIDDEN`/`_NOT_FOUND`；关闭与构建见 `WEBRTC_PREVIEW_CLOSED`、`WEBRTC_BUILD_FAILED`。

## 验证边界

状态优先级、错误/旧帧/重试、不可用模式、诊断采样、预览会话、模态窗焦点、布局 landmark 与 monitor 唯一性由模型与 hooks 持有，改动时在浏览器中核对。跨页复用同一流与切页最后一帧占位、沉浸层手势与 Escape、画质 toast，以及 1440/390 下触达目标、模式分段高度与横向溢出没有自动浏览器门禁。真实设备、实机画面、粗指针与软键盘行为未在仓库测试中验证。
