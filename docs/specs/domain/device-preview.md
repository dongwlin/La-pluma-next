# 设备预览

本域维护跨页共享设备画面的前端会话、服务端简化快照与信令网关；真实设备、ScrcpyOverWebRTC 实机画面与移动端手势需设备侧联调。

## 前端会话与生命周期

- `PreviewSessionProvider` 位于页面 Activity 之外，是预览会话唯一所有者；`usePreviewSessionOwner` 管理 live transport/连接，`usePreviewSnapshotOwner` 管理 snapshot 轮询，`usePreviewInfrastructure` 提供状态与启动能力。页面通过 `DeviceMonitorLayout` 使用共享画面，切页只解除视频绑定并保留最后截留帧，不重建连接/轮询。
- `preview-storage`（version 3）保存 `mode`、画质预设与自定义 fps/最长边/码率；默认模式 `snapshot`，服务端 `/config/preview` 的 `defaultMode` 与 `snapshotIntervalSeconds`（默认 10 秒）只在浏览器无本地 `preview-storage` 时应用；本地偏好优先并多标签刷新后收敛，保留旧版本迁移与 `preview-storage` key。
- 文档隐藏时 live 已开始/建立中的连接保留最多 180 秒缓冲并在超时后释放，snapshot 轮询暂停、恢复可见立即重拍；等待 `startWebrtc` 返回时隐藏立即中止启动。组件卸载释放连接、计时器与轮询；预览动作不改变 Run 身份或设备任务。

## 状态模型

- 状态优先级：`off` → 文档隐藏 paused → 自动化服务不可用 → live error/connected/disconnected/connecting → snapshot stale/error/ready/loading；错误同一时刻只显示一个，live > snapshot > infrastructure。`off` 不渲染 live region，其余通过 sr-only 播报，错误空态/卡片提供重试或打开预览设置。
- 快照结果来自 `GET /api/device/screenshot?source=preview&profileId=...` 返回的 PNG，转成 data URL 展示；请求 20 秒超时，失败保留上一帧并标记“上次成功画面 · 可能已过期”，按服务端间隔重试。设备未对账或快照尚未就绪时服务端返回 problem+json（如 `preview.snapshot_unavailable`），页面显示错误文本不伪造画面。

## 预览设置模态窗

- `PreviewSettingsDialog` 只保留连接与服务状态、断开/取消启动、重连预览、画质设置与连接详情：不提供安装/升级组件、启动/停止服务器或 Agent 按钮。实时模式按需通过 `POST /api/device/preview/ticket` 校验票据并连接同源信令 `/webrtc-signaling`；断开/切回关闭不会调用外部服务停止端点。
- 画质预设/自定义、帧率、最长边、码率与连接详情（信令、ICE、分辨率、FPS、码率、RTT、触控）沿用既有控件与 `statsEnabled` 模态打开时采样规则；首次修改画质 toast 与重连动作保持，重连成功关闭。

## 服务端：快照与信令网关

- `PreviewService` 读取 `settings.preview`（`defaultMode`/`snapshotIntervalSeconds`）并每秒 tick：设备已对账且达到间隔时调用设备截图缓存 PNG（宽/高/时间），`GET /api/device/preview` 返回 `defaultMode`、间隔、快照可用/新鲜度/错误、live 状态、协议参数与 `frameUrl`；`GET /api/device/screenshot?source=preview` 在无缓存时返回 503 `preview.snapshot_unavailable`，不触发额外设备操作。快照缓存与信令独立，设备离线/未对账只影响截图。
- `adapters/preview.Gateway` 代理可选外部/预装 ScrcpyOverWebRTC 信令服务（默认回环 `LA_PLUMA_WEBRTC_PORT=8443`）：只暴露同源 `/webrtc-signaling/api/login` 与 `/webrtc-signaling/connect_client`，其余信令路径 404；`IssueTicket` 使用 `LA_PLUMA_WEBRTC_USERNAME/PASSWORD`（缺省沿用上游 `admin/admin123`，不生成不轮换）向环回上游登录换取 token 并签发一次性 15 秒、上限 256 张、绑定 deviceId 的票据；签发前若设备端 Agent 未在线，会通过活动配置的 ADB 地址执行预装 `agentd/run.sh` 部署并启动 Agent，等待上游 `/devices` 标记在线，离线或失败返回 503 `preview.agent_unavailable`；受管信令服务监听 `0.0.0.0` 供设备回连。默认弱口令只在状态与启动日志中提示迁移，不阻断签发，只改一侧时上游登录失败返回 503。
- WebSocket 升级只接受 `/connect_client?token=`，消费一次票据后代理到上游；丢弃 `Origin`/`Proxy-Authorization`，注入上游 token，登记 viewer 计数；网关关闭断开连接并清票据。login 与 upgrade 都校验 Host/Origin/Sec-Fetch-Site（本地模式只允许同源，跨源返回 403 `auth.signaling_forbidden`）并有签发限流；token 模式下仍受 Bearer 鉴权保护。服务端不提供安装/停止预览组件接口，预装目录 `LA_PLUMA_WEBRTC_DIR` 与外部服务由部署方维护。

## 验证边界

快照轮询、切页保持、文档隐藏恢复、断开/重连与模态窗行为可在浏览器核对（真实设备截图需 ADB）；信令票据/代理与安全守卫可用本地服务验证，真实 WebRTC 视频与触控需要预装/外部 ScrcpyOverWebRTC 与设备，不能由 mock 结果替代。
