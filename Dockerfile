# 前端产物固定在构建机架构上执行，避免目标平台差异。
FROM --platform=$BUILDPLATFORM node:24-alpine AS frontend-builder

ARG VITE_BASE_PATH=/
ENV VITE_BASE_PATH=${VITE_BASE_PATH}
# 国内本地构建可传 --build-arg NPM_REGISTRY=https://registry.npmmirror.com
ARG NPM_REGISTRY=https://registry.npmjs.org

RUN --mount=type=cache,target=/root/.npm \
    npm install -g pnpm@12 --registry=${NPM_REGISTRY}

WORKDIR /src

COPY package.json pnpm-workspace.yaml pnpm-lock.yaml ./
COPY apps/web/package.json ./apps/web/

RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile --filter la-pluma-next-client... \
    --registry=${NPM_REGISTRY}

COPY apps/web/ ./apps/web/

RUN pnpm --filter la-pluma-next-client build

FROM --platform=$BUILDPLATFORM golang:1.26.10-bookworm AS backend-builder

ARG TARGETOS=linux
ARG TARGETARCH
ARG BUILD_REVISION=unknown

WORKDIR /src

COPY go.work ./
COPY packages/maa-go/go.mod packages/maa-go/go.sum ./packages/maa-go/
COPY apps/server/go.mod apps/server/go.sum ./apps/server/

RUN --mount=type=cache,target=/go/pkg/mod \
    sh -c 'cd apps/server && GOWORK=off go mod download'

COPY packages/maa-go/ ./packages/maa-go/
COPY apps/server/ ./apps/server/

COPY --from=frontend-builder /src/apps/web/dist/ ./apps/server/internal/httpapi/web/dist/

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags "-s -w -X main.build=${BUILD_REVISION}" \
      -o /out/lpn-server ./apps/server/cmd/server

FROM debian:bookworm-slim

ARG BUILD_REVISION=unknown
ARG VITE_BASE_PATH=/

LABEL org.opencontainers.image.title="La Pluma Next" \
      org.opencontainers.image.description="MAA 自动化 Web 控制台" \
      org.opencontainers.image.source="https://github.com/dongwlin/La-pluma-next" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.revision="${BUILD_REVISION}"

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
      adb \
      ca-certificates \
      curl \
      git \
      libatomic1 \
      libgomp1 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=backend-builder /out/lpn-server /usr/local/bin/lpn-server
RUN mkdir -p /usr/share/doc/lpn
COPY apps/server/internal/adapters/preview/assets/LICENSE-scrcpy.txt /usr/share/doc/lpn/LICENSE-scrcpy.txt

# 运行期可写目录全部在 /app 下并归应用用户所有；容器以 root 启动只为修复挂载卷
# 属主，随后由 entrypoint 用 setpriv 降权，应用进程始终以 PUID:PGID 运行。
RUN mkdir -p /app/server/data /app/config/maa /app/data/maa /app/state/maa /app/home \
    && chown -R 1000:1000 /app/server/data /app/config/maa /app/data /app/state /app/home

COPY docker-entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

EXPOSE 3000 50000/udp

ENV PORT=3000 \
    LA_PLUMA_BASE_PATH=${VITE_BASE_PATH} \
    LA_PLUMA_DATA_DIR=/app/server/data \
    MAA_CONFIG_DIR=/app/config/maa \
    MAA_DATA_DIR=/app/data/maa \
    MAA_STATE_DIR=/app/state/maa \
    LA_PLUMA_PREVIEW_UDP_PORT=50000 \
    HOME=/app/home

HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 \
    CMD scheme=http; if [ -n "$LA_PLUMA_HTTPS_CERT_PATH" ]; then scheme=https; fi; curl -fk "$scheme://localhost:${PORT:-3000}/health" || exit 1

WORKDIR /app
ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["lpn-server"]
