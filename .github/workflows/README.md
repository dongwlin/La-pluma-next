# GitHub Actions 配置说明

`ci.yml` 是 PR、main、版本 tag 和手动运行的统一入口；`container-build.yml` 复用两个架构的镜像构建和启动检查。

## 检查与发布

| 触发 | 执行内容 |
| --- | --- |
| PR、手动运行分支 | 源码、独立类型门禁、样式检查；并行构建及启动 amd64、arm64 镜像，不推送 |
| main 推送 | 源码、独立类型门禁与样式检查，不构建镜像 |
| `v*` tag | 源码校验与原生双架构构建并行；启动检查和 `verify` 通过后合并并发布镜像，镜像发布成功后创建或更新 GitHub Release |

`push`（main）通过 `paths-ignore` 排除 `docs/**`、`screenshots/**`、`**.md` 和 `LICENSE`；仅这些文件变更时不触发工作流。PR、tag 推送和手动运行不受路径过滤影响。

源码检查按职责并行：`checks` 校验工作流与发布 tag，`client-checks` 运行客户端护栏、Lint 和样式检查，`client-build` 运行客户端类型检查、生产构建与预缓存校验，`server-checks` 检查 Go 格式、`golangci-lint` 静态分析、构建与 `go vet` `packages/maa-go` 和 `apps/server`，并运行 Go 分层护栏。本地 `pnpm verify` 运行客户端 verify 与等价的 Go 检查。

源码检查与镜像检查的宿主机 Node 版本在两个工作流中固定，并保持一致。Go 工具链固定为 `1.26.10`，与 `apps/server/go.mod` 的 `go` 版本一致；Go 静态分析工具固定为 `golangci-lint` `v2.14.0`；更新版本时同步更新工作流与文档。应用运行时下限仍由根 `package.json` 的 `engines` 定义。

分支保护继续要求 **`verify`**。它要求各必需源码检查成功；PR/手动分支运行要求普通双架构构建成功，tag 要求发布双架构构建成功。任何必需任务失败、取消或意外跳过均阻止通过。PR 新提交取消旧运行；tag 发布不自动取消正在执行的同 tag 运行。

`checks` 校验发布 tag 与根 `package.json` 版本一致、提交已进入 `origin/main`。版本提升、`RELEASE_NOTE.md` 编写和打 tag 的步骤见[维护说明](../../docs/development/maintaining.md#发布流程)。

tag 发布在 `publish` 成功后运行 `release` 任务：GitHub Release 正文取自根目录 `RELEASE_NOTE.md`，缺失或为空时回退为 GitHub 自动生成的 release notes；正式 tag 直接发布，带预发布后缀的 tag 标记为 prerelease。任务按 tag 更新已有 Release，不重复创建；`--verify-tag` 确保不会凭空创建 tag。

## 镜像标签

镜像地址为 `ghcr.io/<仓库所有者的小写名称>/<仓库名的小写名称>`。标签由 `docker/metadata-action` 的 semver 规则生成：正式版 `v0.0.6` 生成 `0.0.6`、`0.0`、`0` 和 `latest`；预发布如 `v0.1.0-rc.1` 只生成完整版本标签。

发布使用 `docker buildx imagetools create` 合并两个已验证的平台 digest。遵循 Docker 的普通可变标签语义，重跑会重新构建并更新对应标签；补发旧正式版本也会更新 `latest` 等别名。需要固定具体内容时使用 digest。

默认仅有 `contents: read`，`release-build` 和 `publish` 申请 `packages: write`，`release` 申请 `contents: write` 用于创建或更新 GitHub Release；均使用内置 `GITHUB_TOKEN`，无需额外 secret。

## 容器与缓存

两个架构分别使用 `ubuntu-26.04`、`ubuntu-26.04-arm` 原生 runner，避免 QEMU。Dockerfile 的前端阶段固定为 `$BUILDPLATFORM`。

`scripts/ci/smoke-image.mjs IMAGE [--base-path /la-pluma-next/]` 在镜像内验证：

- 运行时内容：镜像以非 root 的 `PUID:PGID` 运行，包含 `lpn-server`、`adb`、`git` 与证书；不要求 Node 运行时；
- 根路径与子路径：内嵌前端产物位于配置的 base path、深链接回落应用壳、hashed assets 带 immutable 缓存与 CSP、`/health` 200 与 `/readiness` 503（空数据且未连接 Core/设备时的期望结果）、API Bearer 鉴权（401/200）、`problem+json` 错误码、`/api/agent/*` 与旧 `/webrtc-signaling` 端点返回 404、内置预览状态与 `POST /api/device/preview/sessions` 鉴权/校验、许可证文件存在；
- HTTPS：自签名证书下重复上述检查，并确认同一端口不再应答明文 HTTP；
- 旧数据卷：预置旧版用户配置与 Run 存储后启动并自动迁移，通过新 API 读取 profile 与养成队列；优雅停止后旧 JSON 文件字节未改写且 `state.db`、`migration-report.json` 存在；
- 恢复模式：`--recover` 仅绑定容器回环并显示恢复页；预置连续三次启动失败状态后，新进程进入 `startup.crash_loop` 恢复页且不创建数据库。

每个场景都使用临时数据、`--network=none` 和设备访问禁用。`container-build.yml` 为子路径单独构建一个只加载、不推送的变体，仅用于上述冒烟；冒烟通过后才导出平台 digest，发布合并仍只使用已验证 digest。冒烟不连接真实设备，不替代真机矩阵。

构建读取 GHCR 的 `buildcache-amd64`、`buildcache-arm64`，只有发布任务写入。缓存缺失可冷构建，缓存导出失败不阻断镜像发布。Dockerfile 的 cache mount 只复用同一本地 builder，不自动进入外部层缓存。首次发布后，在 GitHub Package settings 中将镜像设为 Public，供用户和 fork PR 匿名读取。

## 本地复现

先使用与 `ci.yml` 相同的 Node 版本。

```bash
actionlint
pnpm --filter la-pluma-next-client guardrails
pnpm --filter la-pluma-next-client lint
pnpm --filter la-pluma-next-client build
pnpm --filter la-pluma-next-client stylelint
test -z "$(gofmt -l packages/maa-go apps/server)"
golangci-lint run ./apps/server/... ./packages/maa-go/...
CGO_ENABLED=0 go build ./packages/maa-go/...
CGO_ENABLED=0 go vet ./packages/maa-go/...
CGO_ENABLED=0 go build ./apps/server/...
CGO_ENABLED=0 go vet ./apps/server/...
go run ./apps/server/cmd/archcheck

# 只在本机构建和检查，不推送
docker buildx build --load --platform linux/amd64 -t la-pluma-next:ci .
node scripts/ci/smoke-image.mjs la-pluma-next:ci

# 子路径构建单独冒烟（HTTPS 场景需要本机 openssl 生成一次性自签名证书）
docker buildx build --load --platform linux/amd64 \
  --build-arg VITE_BASE_PATH=/la-pluma-next/ -t la-pluma-next:ci-subpath .
node scripts/ci/smoke-image.mjs la-pluma-next:ci-subpath --base-path /la-pluma-next/
```
