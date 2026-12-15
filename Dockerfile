# syntax=docker/dockerfile:1
#
# InfraDash server image.
#
#   docker build --build-arg VERSION=1.2.3 -t infradash:1.2.3 .
#   docker buildx build --platform linux/amd64,linux/arm64 -t ghcr.io/infradash/infradash:1.2.3 .
#
# Stages:
#   web     builds the SPA (pnpm, frozen lockfile)
#   gosrc   Go modules + sources with the SPA copied into webui/dist (embedded)
#   server  infradash-server for the target platform (TARGETOS/TARGETARCH)
#   agents  agent + installer for linux amd64/arm64 + checksums.txt, served to
#           monitored hosts from /opt/infradash/dist (INFRADASH_DIST_DIR)
#   final   distroless/static, non-root, no shell
#
# Every build stage runs on the build platform and cross-compiles (CGO is off),
# so multi-arch builds need no emulation. The agents stage does not depend on
# the target platform: BuildKit builds it once for all platforms.

ARG GO_VERSION=1.27
ARG NODE_VERSION=26
ARG PNPM_VERSION=12.24.0

# ---------------------------------------------------------------------- web --
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-alpine AS web
ARG PNPM_VERSION
# pnpm's own install hooks are optional (launcher tuning): skipped explicitly.
RUN npm install --global --no-fund --no-audit --ignore-scripts "pnpm@${PNPM_VERSION}"
WORKDIR /src/web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN --mount=type=cache,id=infradash-pnpm,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# -------------------------------------------------------------------- gosrc --
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS gosrc
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY go.mod go.sum ./
RUN --mount=type=cache,id=infradash-gomod,target=/go/pkg/mod \
    go mod download
COPY cmd/ cmd/
COPY pkg/ pkg/
COPY internal/ internal/
COPY deploy/embed.go deploy/install.sh deploy/
# .dockerignore keeps any local SPA build out: the image always embeds the
# one built above.
COPY --from=web /src/web/dist/ internal/server/webui/dist/

# ------------------------------------------------------------------- server --
FROM gosrc AS server
ARG VERSION=dev
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,id=infradash-gomod,target=/go/pkg/mod \
    --mount=type=cache,id=infradash-gobuild,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/infradash-server ./cmd/infradash-server

# ------------------------------------------------------------------- agents --
FROM gosrc AS agents
ARG VERSION=dev
# File names follow protocol.ArtifactName (<os>-<arch>-<binary>), like make dist.
RUN --mount=type=cache,id=infradash-gomod,target=/go/pkg/mod \
    --mount=type=cache,id=infradash-gobuild,target=/root/.cache/go-build \
    set -eu; \
    mkdir -p /out/dist; \
    for arch in amd64 arm64; do \
        for bin in infradash-agent infradash-installer; do \
            GOOS=linux GOARCH=$arch go build -ldflags "-s -w -X main.version=${VERSION}" \
                -o "/out/dist/linux-$arch-$bin" "./cmd/$bin"; \
        done; \
    done; \
    cd /out/dist && sha256sum linux-* > checksums.txt && cat checksums.txt

# -------------------------------------------------------------------- final --
FROM gcr.io/distroless/static-debian13:nonroot
ARG VERSION=dev
ARG REVISION=unknown
ARG CREATED=unknown
LABEL org.opencontainers.image.title="InfraDash" \
      org.opencontainers.image.description="Self-hosted infrastructure dashboard: servers, VMs, containers, IPAM, storage, backups, bandwidth, monitoring, topology and anti-DDoS" \
      org.opencontainers.image.url="https://github.com/infradash/infradash" \
      org.opencontainers.image.source="https://github.com/infradash/infradash" \
      org.opencontainers.image.documentation="https://github.com/infradash/infradash/blob/main/docs/deployment.md" \
      org.opencontainers.image.vendor="InfraDash" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.created="${CREATED}"

COPY --from=server /out/infradash-server /infradash-server
COPY --from=agents /out/dist/ /opt/infradash/dist/

ENV INFRADASH_LISTEN=:8080 \
    INFRADASH_DIST_DIR=/opt/infradash/dist
EXPOSE 8080
# 65532:65532, the distroless "nonroot" user. The server needs no write access
# to the filesystem (state lives in PostgreSQL), so the root fs can be read-only.
USER nonroot:nonroot
HEALTHCHECK --interval=30s --timeout=6s --start-period=60s --retries=3 \
    CMD ["/infradash-server", "--healthcheck"]
ENTRYPOINT ["/infradash-server"]
