# 设备预览

本域维护跨页共享设备画面的前端会话、服务端简化快照与内置 WebRTC 实时预览；真实设备画面、触控与按键注入需 ADB 与设备侧联调。

## 前端会话与生命周期

- `PreviewSessionProvider` 位于页面 Activity 之外，是预览会话唯一所有者；`usePreviewSessionOwner` 管理 live transport/连接，`usePreviewSnapshotOwner` 管理 snapshot 轮询，`usePreviewInfrastructure` 提供状态与启动能力。页面通过 `DeviceMonitorLayout` 使用共享画面，切页只解除视频绑定并保留最后截留帧，不重建连接/轮询。
- `preview-storage`（version 3）保存 `mode`、画质预设与自定义 fps/最长边/码率；默认模式 `snapshot`，服务端 `/config/preview` 的 `defaultMode` 与 `snapshotIntervalSeconds`（默认 10 秒）只在浏览器无本地 `preview-storage` 时应用；本地偏好优先并多标签刷新后收敛，保留旧版本迁移与 `preview-storage` key。
- 文档隐藏时 live 已开始/建立中的连接保留最多 180 秒缓冲并在超时后释放，snapshot 轮询暂停、恢复可见立即重拍；等待启动会话返回时隐藏立即中止启动。组件卸载释放连接、计时器与轮询；预览动作不改变 Run 身份或设备任务。
- 浏览器实时会话先创建只收视频的 `RTCPeerConnection` 与 `input-channel` data channel，等待首个本地 ICE 候选（或收集完成）后把 offer 提交到同源 `POST /api/device/preview/sessions`，应用应答并等待媒体连接；WebRTC 瞬断保留 4 秒恢复窗口，断开或卸载时尽力 `DELETE /api/device/preview/sessions/{sessionId}`，服务端同时通过 WebRTC 断连超时回收。触控坐标直接按当前视频画面尺寸归一，不再依赖单独的 `device_info` 消息；`input-channel` 打开后即可触控、请求关键帧与导航按键；实时画面（含沉浸全屏）仅对视频元素拦截浏览器右键菜单，鼠标右键按下映射为 Android 返回键（`KEYCODE_BACK`）；沉浸全屏先显示当前帧海报并主动请求关键帧，直到全屏视频首帧就绪；当前执行配置变化时释放并重建 live 会话，会话创建成功后刷新预览服务状态。

## 状态模型

- 状态优先级：`off` → 文档隐藏 paused → 自动化服务不可用 → live error/connected/disconnected/connecting → snapshot stale/error/ready/loading；错误同一时刻只显示一个，live > snapshot > infrastructure。`off` 不渲染 live region，其余通过 sr-only 播报，错误空态/卡片提供重试或打开预览设置。
- 快照结果来自 `GET /api/device/screenshot?source=preview&profileId=...` 返回的 PNG，转成 data URL 展示；状态读取 `GET /api/device/preview?profileId=` 携带当前 profile；请求 20 秒超时，失败保留上一帧并标记“上次成功画面 · 可能已过期”，按服务端间隔重试。设备未对账或快照尚未就绪时服务端返回 problem+json（如 `preview.snapshot_unavailable`），页面显示错误文本不伪造画面。
- live 启动失败或会话错误通过 problem+json、WebRTC 状态与 `input-channel` 错误消息显示明确原因（如 ADB 未授权/离线、scrcpy-server 部署或启动失败、媒体端口不可用、并发会话上限、视频流超限）；快照模式在实时预览不可用时保持可用。

## 预览设置模态窗

- `PreviewSettingsDialog` 只保留连接与服务状态、断开/取消启动、重连预览、画质设置与连接详情：不提供安装/升级组件、启动/停止服务器或 Agent 按钮。实时模式通过同源会话接口建立 WebRTC；断开/切回关闭只释放会话，不调用外部服务停止端点。
- 画质预设/自定义、帧率、最长边、码率与连接详情（连接、ICE、分辨率、FPS、码率、RTT、触控）沿用既有控件与 `statsEnabled` 模态打开时采样规则；首次修改画质 toast 与重连动作保持，重连成功关闭。

## 服务端：快照与内置实时预览

- `PreviewService` 读取 `settings.preview`（`defaultMode`/`snapshotIntervalSeconds`）并每秒 tick：以当前 active profile 调用设备截图并按其 profile ID 缓存 PNG（宽/高/时间）；`GET /api/device/preview?profileId=` 返回 `defaultMode`、间隔、指定 profile（省略时 active）的快照可用/新鲜度/错误、live 状态与 `frameUrl`；`GET /api/device/screenshot?source=preview&profileId=` 按请求 profile 读取其缓存，缓存缺失且设备已对账时按需抓取该 profile（同 profile 并发抓取合并），多 profile 切换不会复用彼此画面；设备未对账或无可用 profile 返回 503 `preview.snapshot_unavailable`，按需抓取失败返回设备截图错误并记录到对应 profile 状态。快照缓存与信令独立，设备离线/未对账只影响截图。
- `adapters/preview.Gateway` 是服务端内置实时预览实现：使用纯 Go Pion WebRTC 作为媒体/信令端，内嵌固定版本官方 scrcpy-server v5.2 与其 Apache-2.0 许可证（`assets/scrcpy-server-v5.2` / `assets/LICENSE-scrcpy.txt`，Docker 镜像同时保留 `/usr/share/doc/lpn/LICENSE-scrcpy.txt`），不依赖 `LA_PLUMA_WEBRTC_DIR`、外部信令服务、`agentd/run.sh` 或上游账号密码；旧 `LA_PLUMA_WEBRTC_*` 变量会被忽略并在启动日志提示清理。
- 会话接口：`POST /api/device/preview/sessions` 接受 `{profileId?, deviceId?, offer:{type:"offer", sdp}, scrcpyOptions?:{maxFps, maxSize, bitrate}}`，用活动/指定 profile 的 ADB 路径与地址部署并启动设备端 scrcpy-server，返回 `{sessionId, answer:{type:"answer", sdp}}`；offer 与 answer 均携带完整 ICE 候选（IPv4 host candidate 默认仅接受请求 Host 的 IPv4 字面量或 `localhost`，域名需通过 `LA_PLUMA_PREVIEW_ADVERTISED_HOST` 显式配置，解析绑定会话 setup 上下文与超时；媒体 UDP 端口默认 50000，可用 `LA_PLUMA_PREVIEW_UDP_PORT` 覆盖）。`DELETE /api/device/preview/sessions/{sessionId}` 幂等关闭会话；未建立连接超过 30 秒、WebRTC failed/closed 或 disconnected 超过 5 秒时自动关闭。
- 设备端管理：复用 profile 的 ADB 配置，先以 `get-state` 验证授权/在线（host:port 地址在需要时尝试 `adb connect`），仅在设备端文件大小不匹配时推送内置 `scrcpy-server-v5.2` 到 `/data/local/tmp/la-pluma-scrcpy-server-v5.2.jar`，以 `app_process` 启动 `com.genymobile.scrcpy.Server 5.2`（`audio=false`、`video_codec=h264`、`control=true`、画质参数）。优先使用 `adb reverse` 连接视频与控制通道，失败时回退 `adb forward`；会话关闭时关闭 socket、终止本机 adb 进程组并清理 reverse/forward 规则。PlayCover 预设按既有规则返回 503。
- 媒体与输入：解析 scrcpy v5.2 视频流（64 字节设备信息、4 字节 codec id、12 字节 session meta 分辨率更新、12 字节帧头 `config/key/PTS/size`），把 SPS/PPS 合并到关键帧后由 H264 `TrackLocalStaticSample` 发送到浏览器；服务端到浏览器的帧队列有界（最多 4 帧，字节上限按 `scrcpyOptions` 的 `maxSize`/`bitrate` 推导并覆盖 config+关键帧），关键帧到达时抢占旧队列，溢出、等待关键帧、分辨率变化以及发送端 RTCP PLI/FIR 或 `request_keyframe` 消息会清队列并按节流（250 ms）请求关键帧（`RESET_VIDEO`），不引入无界缓冲；单包、config 或合并帧超过上限时停止视频流、记录诊断日志并通过 `input-channel` 下发 `{"type":"error","message":...}` 后关闭会话。`input-channel` JSON 的 `touch`/`inject_keycode`/`request_keyframe` 转为 scrcpy 控制消息（触控取消映射为抬起释放，按当前视频尺寸缩放坐标，压力按下/移动为 1、抬起为 0）；控制队列有界，触控移动可丢弃而按下/抬起/按键/RESET 不可丢弃。
- live 状态 `PreviewLiveState` 字段为 `serverRunning`、`devices`、`viewers`、`deviceViewers`、`udpPort` 与 `note`；媒体端口不可用时 `note` 给出明确提示且会话接口返回 503 `preview.media_unavailable`，快照仍可用。设备/组件/协商错误分别使用 `preview.device_unavailable`、`preview.scrcpy_unavailable`、`preview.webrtc_unavailable`、`preview.media_address_unavailable` 与 `preview.session_limit`；旧 `/webrtc-signaling/*` 路由已移除并返回 `404 request.not_found`。

## 验证边界

快照轮询、切页保持、文档隐藏恢复、断开/重连与模态窗行为可在浏览器核对（真实设备截图与实时画面需已授权 ADB）；实时预览还需验证设备端 scrcpy-server 推送/启动/清理、视频与触控/按键注入、并发会话上限和 UDP 端口映射。真实设备链路与 Docker 端口映射需在对应环境人工核对，临时脚本不构成回归测试。
