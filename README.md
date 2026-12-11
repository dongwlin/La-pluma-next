<div align="center">

  # La Pluma Next

  <img src="apps/web/public/logo-graphite.svg" alt="La Pluma Next Logo" width="120" />
  <p><em>一个基于 MAA CLI 的 WebUI</em></p>
  
  [![CI](https://github.com/dongwlin/La-pluma-next/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/dongwlin/La-pluma-next/actions/workflows/ci.yml)
  [![GHCR](https://ghcr-badge.egpl.dev/dongwlin/la-pluma-next/latest_tag?label=ghcr&color=%232496ED)](https://github.com/dongwlin/La-pluma-next/pkgs/container/la-pluma-next)
  [![License](https://img.shields.io/github/license/dongwlin/La-pluma-next)](https://github.com/dongwlin/La-pluma-next/blob/main/LICENSE)
</div>

## 界面预览

<p align="center">
  <img src="screenshots/automation-web-light.png" alt="日常任务桌面端（浅色）" width="75%" align="top" />
  <img src="screenshots/automation-mobile-light.png" alt="日常任务移动端（浅色）" width="21.6%" align="top" />
</p>

## 快速开始

使用 GHCR 预构建镜像，开箱即用。

```bash
docker run -d \
  --name la-pluma-next \
  -p 127.0.0.1:3055:3000 \
  -v /path/to/data:/app/server/data \
  -v /path/to/config:/app/config/maa \
  -v /path/to/maacore:/app/data/maa \
  -v /path/to/maa-state:/app/state/maa \
  -v /path/to/webrtc:/app/data/webrtc \
  -e PUID=$(id -u) \
  -e PGID=$(id -g) \
  -e ADB_ADDRESS=192.168.x.x:5555 \
  -e LA_PLUMA_TOKEN=change-me \
  ghcr.io/dongwlin/la-pluma-next:latest
```

容器以 root 启动只为修复挂载卷属主，应用随后降权为 `PUID:PGID` 运行；把这两个变量设为宿主机运行 Docker 的用户即可保证数据卷可读写。从旧镜像升级时挂载点已变更，见部署指南的迁移步骤。

`LA_PLUMA_TOKEN` 是网络访问的必配项，用于保护 `/api/*` 与 WebRTC 票据入口；请替换为足够长的随机值。上面的端口映射只监听本机回环地址；需要手机或局域网访问时，确认 token 已配置并配合防火墙后再改为 `-p 3055:3000`。

浏览器打开 [http://localhost:3055](http://localhost:3055)。环境变量、HTTPS/PWA、子路径、Docker Compose 与本地构建见 [部署指南](docs/guides/deployment.md)。

## 文档

完整索引见 [文档索引](docs/README.md)，常用文档如下：

| 文档 | 内容 |
| --- | --- |
| [功能概览](docs/guides/features.md) | 控制台、自动化流程、作业与肉鸽、数据养成等详细功能 |
| [部署指南](docs/guides/deployment.md) | Docker 镜像、环境变量、HTTPS/PWA、子路径与 Compose |
| [配置与跨平台支持](docs/guides/configuration.md) | 运行平台、ADB 连接、Telegram 通知与 Bot 命令 |
| [Agent API 使用指南](docs/api/agent.md) | manifest/status/actions、执行流程、幂等与鉴权 |
| [架构与技术栈](docs/architecture/README.md) | 前后端边界、技术栈与代码边界 |
| [开发文档](docs/development/README.md) | 多 worktree、样式治理与文件类型 |
| [维护说明](docs/development/maintaining.md) | 分支管理、发布流程与兼容性标识 |

## 贡献

欢迎提交 Issue 和 Pull Request！

## 许可证

本项目基于 La Pluma 开发，采用 [MIT License](LICENSE) 发布，保留上游作者的版权声明。

## 致谢

La Pluma Next 是 [La Pluma](https://github.com/mps233/La-pluma) 的社区维护分支，自 2026-10 起独立维护，不再跟随上游更新。

- [MAA (MaaAssistantArknights)](https://github.com/MaaAssistantArknights/MaaAssistantArknights) - 明日方舟游戏助手
- [maa-cli](https://github.com/MaaAssistantArknights/maa-cli) - MAA 命令行工具
