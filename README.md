<div align="center">

  # La Pluma Next

  <img src="apps/web/public/logo-graphite.svg" alt="La Pluma Next Logo" width="120" />
  <p><em>面向 MAA 的现代 Web 控制台</em></p>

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

```bash
docker run -d \
  --name la-pluma-next \
  -p 3055:3000 \
  -p 50000:50000/udp \
  -v /path/to/data:/app/server/data \
  -v /path/to/config:/app/config/maa \
  -v /path/to/maacore:/app/data/maa \
  -v /path/to/maa-state:/app/state/maa \
  -e LA_PLUMA_HOST=0.0.0.0 \
  -e PUID=$(id -u) \
  -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest
```

默认发布 `3055/tcp` 与 `50000/udp` 到宿主机所有网络接口，未设置 `LA_PLUMA_TOKEN` 时无需访问令牌即可使用；需要保护时可在命令中追加 `-e LA_PLUMA_TOKEN=change-me`（或取消 `.env.example` 中对应注释），并建议按需配合防火墙限制来源。

浏览器打开 [http://localhost:3055](http://localhost:3055)。

## 文档

完整索引见 [文档索引](docs/README.md)，常用文档如下：

| 文档 | 内容 |
| --- | --- |
| [功能概览](docs/guides/features.md) | 控制台、自动化流程、作业与肉鸽、数据养成等详细功能 |
| [配置与跨平台支持](docs/guides/configuration.md) | MAA 目录、设置页能力、ADB、设备预览与通知 |
| [部署指南](docs/guides/deployment.md) | Docker 镜像、Core/资源安装、环境变量、HTTPS/PWA、子路径与 Compose |
| [迁移、回滚与恢复](docs/guides/migration.md) | 旧数据迁移、切换步骤、备份恢复与恢复模式 |
| [HTTP API 与 OpenAPI](docs/api/http.md) | 鉴权、Run、任务目录、领域端点与 problem+json |
| [架构与技术栈](docs/architecture/README.md) | 前后端边界、技术栈与代码边界 |
| [开发文档](docs/development/README.md) | 多 worktree、样式治理与文件类型 |
| [维护说明](docs/development/maintaining.md) | 分支管理、发布流程与兼容性标识 |

## 贡献

欢迎提交 Issue 和 Pull Request！

## 许可证

本项目采用 [MIT License](LICENSE) 发布。

## 致谢

La Pluma Next 是 [La Pluma](https://github.com/mps233/La-pluma) 的社区维护分支，自 2026-10 起独立维护，不再跟随上游更新。

- [MAA (MaaAssistantArknights)](https://github.com/MaaAssistantArknights/MaaAssistantArknights) - 明日方舟游戏助手
