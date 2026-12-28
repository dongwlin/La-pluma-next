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

使用 GHCR 预构建镜像。镜像内是 Go 服务端 `lpn-server` 与内嵌前端产物，运行依赖 ADB、git、ca-certificates 与可选挂载的 MaaCore/资源。

```bash
docker run -d \
  --name la-pluma-next \
  -p 127.0.0.1:3055:3000 \
  -v /path/to/data:/app/server/data \
  -v /path/to/config:/app/config/maa \
  -v /path/to/maacore:/app/data/maa \
  -v /path/to/maa-state:/app/state/maa \
  -v /path/to/webrtc:/app/data/webrtc \
  -e LA_PLUMA_HOST=0.0.0.0 \
  -e LA_PLUMA_TOKEN=change-me \
  -e PUID=$(id -u) \
  -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest
```

容器以 root 启动只为修复挂载卷属主，应用随后降权为 `PUID:PGID` 运行；把这两个变量设为宿主机运行 Docker 的用户即可保证数据卷可读写。`LA_PLUMA_TOKEN` 是非回环监听与网络访问的必配项，请替换为足够长的随机值。上面的端口映射只监听本机回环地址；需要手机或局域网访问时，确认 token 已配置并配合防火墙后再改为 `-p 3055:3000`。

镜像不内置 MaaCore 与游戏资源。挂载的 `/app/data/maa` 为空时，首次运行安装命令（同一组挂载与 `PUID`/`PGID`）：

```bash
docker run --rm \
  -v /path/to/maacore:/app/data/maa \
  -v /path/to/maa-state:/app/state/maa \
  -e PUID=$(id -u) -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest \
  lpn-server core install --version v6.22.0 --dir /app/data/maa

# 如已有单独的资源目录或需要指定资源源
docker run --rm \
  -v /path/to/maacore:/app/data/maa \
  -e PUID=$(id -u) -e PGID=$(id -g) \
  ghcr.io/dongwlin/la-pluma-next:latest \
  lpn-server resource install --dir /app/data/maa --force
```

Core 与资源也可在服务启动后通过“配置 → 组件更新”的维护任务在线更新；成功后服务在进程内重载 Core/资源，失败保留旧版本或进入 Core 不可用降级态，不重启进程。浏览器打开 [http://localhost:3055](http://localhost:3055)。

本地开发需要 Node.js 24+、pnpm 12+、Go 1.26.10+ 与 ADB；真实任务还需要可用的 MaaCore 与资源目录（`LA_PLUMA_CORE_DIR`、`LA_PLUMA_RESOURCE_DIR`，或 `MAA_DATA_DIR` 下的默认位置）。安装依赖后在仓库根目录运行：

```bash
pnpm install
ADB_ADDRESS=192.168.x.x:5555 \
LA_PLUMA_CORE_DIR=/path/to/maa \
LA_PLUMA_RESOURCE_DIR=/path/to/maa \
pnpm dev
```

`pnpm build` 构建前端并把产物同步到服务端嵌入目录，再编译 Go 服务端；`pnpm verify` 运行客户端 verify 与 Go 格式/构建/vet/分层护栏。部署、环境变量、HTTPS/PWA、子路径与 Compose 见[部署指南](docs/guides/deployment.md)；从旧版本切换与回滚见[迁移手册](docs/guides/migration.md)。

## 文档

完整索引见 [文档索引](docs/README.md)，常用文档如下：

| 文档 | 内容 |
| --- | --- |
| [功能概览](docs/guides/features.md) | 控制台、自动化流程、作业与肉鸽、数据养成等详细功能 |
| [配置与跨平台支持](docs/guides/configuration.md) | MAA 目录、设置页能力、ADB、设备预览与通知 |
| [部署指南](docs/guides/deployment.md) | Docker 镜像、环境变量、HTTPS/PWA、子路径与 Compose |
| [迁移、回滚与恢复](docs/guides/migration.md) | 旧数据迁移、切换步骤、备份恢复与恢复模式 |
| [HTTP API 与 OpenAPI](docs/api/http.md) | 鉴权、Run、任务目录、领域端点与 problem+json |
| [架构与技术栈](docs/architecture/README.md) | 前后端边界、技术栈与代码边界 |
| [开发文档](docs/development/README.md) | 多 worktree、样式治理与文件类型 |
| [维护说明](docs/development/maintaining.md) | 分支管理、发布流程与兼容性标识 |

## 贡献

欢迎提交 Issue 和 Pull Request。

## 许可证

本项目基于 La Pluma 开发，采用 [MIT License](LICENSE) 发布，保留上游作者的版权声明。

## 致谢

La Pluma Next 是 [La Pluma](https://github.com/mps233/La-pluma) 的社区维护分支，自 2026-10 起独立维护，不再跟随上游更新。

- [MAA (MaaAssistantArknights)](https://github.com/MaaAssistantArknights/MaaAssistantArknights) - 明日方舟游戏助手
