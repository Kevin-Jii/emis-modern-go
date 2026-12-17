# EMIS 服务镜像（源码构建版，CI 或本地 Docker 使用）
# 用法: docker build -f deploy/Dockerfile --build-arg SERVICE=platform -t emis/platform:latest .
# SERVICE 取值: platform / emergency / firstaid / aesthetic / forms / migrate
# 生产服务器不做源码构建（2 核 3.5G），走 deploy/build-images.sh 交叉编译 + Dockerfile.prebuilt。

ARG GO_VERSION=1.26
ARG ALPINE_VERSION=3.20

FROM golang:${GO_VERSION}-alpine AS build
ARG SERVICE=platform
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" \
      -o /out/service ./cmd/${SERVICE}

FROM alpine:${ALPINE_VERSION}
ARG SERVICE=platform
# 固定 uid/gid 10001: 服务器 bind mount 的 config.prod.yaml 需 chown 10001:10001 才能被非 root 容器读
RUN apk add --no-cache ca-certificates tzdata wget \
 && addgroup -g 10001 emis && adduser -D -u 10001 -G emis emis \
 && mkdir -p /app/bin /app/config /app/var/platform-files \
 && chown -R emis:emis /app
ENV TZ=Asia/Shanghai \
    EMIS_AUTH_CONFIG=/app/config/config.yaml \
    EMIS_SERVICE=${SERVICE}
WORKDIR /app
COPY --from=build /out/service /app/bin/service
COPY migrations /app/migrations
USER emis
ENTRYPOINT ["/app/bin/service"]
