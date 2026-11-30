# 维护说明

La Pluma Next 是 [mps233/La-pluma](https://github.com/mps233/La-pluma) 的社区维护分支，自 2026-10 起独立维护，不再跟随上游分支。

## 分支与合并

- `main` 是集成分支，已开启分支保护，要求 `verify` 状态检查通过，并禁止 force push 和删除。汇总门禁定义在 `.github/workflows/ci.yml`，同时约束源码与适用的镜像检查；纯文档变更合入 main 时不再重复触发 CI。
- 日常改动使用主题分支，通过 Pull Request 合并。

## 发布流程

1. 在主题分支提升根目录 `package.json` 版本，通过 Pull Request 合入 `main`。子包不参与发布，保持 `0.0.0`。先只改版本、不建 tag，避免 squash 合并后 tag 指向未进入 main 的旧提交：

   ```bash
   pnpm version patch --no-git-tag-version
   ```

   也可显式指定版本（如 `pnpm version 0.1.0-rc.1 --no-git-tag-version`）。

2. 合并后更新本地 main，再为该提交创建并推送 annotated tag：

   ```bash
   git switch main
   git pull --ff-only origin main
   release_version=$(node -p "require('./package.json').version")
   git tag -a "v${release_version}" -m "Release v${release_version}"
   git push origin "v${release_version}"
   ```

3. CI 校验根版本及 main 归属，并行运行源码校验和原生双架构构建、启动检查。`verify` 汇总通过后发布多架构镜像。正式版更新完整版本、主次版本别名及 `latest`；预发布只产生完整版本标签。标签可覆盖，补发旧正式版本也会更新别名。
4. 在 GitHub Releases 补充变更说明。

检查、权限、缓存与发布标签的规则见[工作流说明](../../.github/workflows/README.md)。main 推送不发布镜像，手动运行分支也只验证。

## 容器镜像

- 镜像地址：`ghcr.io/dongwlin/la-pluma-next`。
- 首次发布后，在 GitHub Package settings 把镜像可见性设为 `Public`；私有镜像拉取前需要 `docker login ghcr.io`。

## 兼容性标识

项目名称已改为 La Pluma Next，但以下内部标识保持不变，避免破坏已有部署和配置：

- 环境变量前缀 `LA_PLUMA_*`
- CSS 类名 `la-pluma-*`、localStorage key `la-pluma-*`
- HTTP 头 `x-la-pluma-*`
- Agent API 标识 `la-pluma-agent-api`

## 外部运行时依赖

WebRTC 安装会从 `hqw700/ScrcpyOverWebRTC` 的 GitHub Release 下载 `cloudphone-v0.4.3.zip`，并校验固定 SHA-256。为保证长期可安装，建议把该压缩包镜像到本仓库 Release，并在上游资产失效时更新 `apps/server/src/services/webrtcRuntime.ts` 中的 `RELEASE_URL`。

## 运行数据与回滚

- 性能采样结果默认写入 Git 忽略的 `apps/web/test-results/performance/`；长期文档只描述采样方法与指标限制，不能把某次基准数据当作未来版本的持续保证。
- 回滚服务端前必须确认目标版本能读取当前 Run 文件格式；不支持的格式保持 fail-closed，不得删除 Run 文件绕过准入关闭。
- 回滚前端前应确认正在执行的 Run、持久化身份与外部设备占用，并检查目标版本对 `waiting`、幂等键与按身份停止的支持；不得清空服务端记录或因为旧页面没有新字段就重提执行。
- 真实设备联调依赖 `maa` CLI、MaaCore 及资源、ADB；临时复现与浏览器核对不能证明设备侧可用。
