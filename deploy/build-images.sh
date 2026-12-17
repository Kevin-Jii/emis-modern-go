#!/usr/bin/env bash
# EMIS 生产镜像构建（在 Mac 上执行）
#
# 流程: 交叉编译 linux/amd64 二进制 -> 打包瘦镜像 -> 导出 tar 供 scp 到服务器 podman load。
# 服务器只有 2 核 3.5G，不在服务器上编译。
#
# 用法:
#   ./deploy/build-images.sh              # 标签 latest
#   EMIS_IMAGE_TAG=20261217 ./deploy/build-images.sh
#
# 前置: 本机有 podman 或 docker（脚本自动探测，优先 podman 以匹配服务器运行时）。
set -euo pipefail

cd "$(dirname "$0")/.."

TAG="${EMIS_IMAGE_TAG:-latest}"
SERVICES=(platform emergency firstaid aesthetic forms migrate)
BIN_DIR="dist/linux-amd64"
IMG_DIR="dist/images"

RUNTIME=""
if command -v podman >/dev/null 2>&1; then
  RUNTIME=podman
elif command -v docker >/dev/null 2>&1; then
  RUNTIME=docker
else
  echo "本机没有 podman/docker，改为只编译二进制并打部署包，镜像在服务器上构建。"
fi

mkdir -p "$BIN_DIR" "$IMG_DIR"

for svc in "${SERVICES[@]}"; do
  echo "==> 编译 $svc (linux/amd64)"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" -o "$BIN_DIR/$svc" "./cmd/$svc"
done

if [ -n "$RUNTIME" ]; then
  for svc in "${SERVICES[@]}"; do
    echo "==> 打包镜像 emis/$svc:$TAG"
    "$RUNTIME" build --platform linux/amd64 \
      -f deploy/Dockerfile.prebuilt \
      --build-arg "SERVICE=$svc" \
      -t "emis/$svc:$TAG" .
    echo "==> 导出 $IMG_DIR/emis-$svc-$TAG.tar"
    "$RUNTIME" save -o "$IMG_DIR/emis-$svc-$TAG.tar" "emis/$svc:$TAG"
  done

  echo
  echo "完成。产物:"
  ls -lh "$IMG_DIR"/*-"$TAG".tar
  echo
  echo "上传到服务器后执行:"
  echo "  for f in emis-*-$TAG.tar; do podman load -i \"\$f\"; done"
else
  # 无容器运行时: 打部署包（二进制 + migrations + deploy 配置），服务器上 podman build
  BUNDLE="$IMG_DIR/emis-bundle-$TAG.tar.gz"
  echo "==> 打部署包 $BUNDLE"
  tar -czf "$BUNDLE" \
    "$BIN_DIR" \
    migrations \
    deploy/Dockerfile.prebuilt \
    deploy/docker-compose.prod.yml \
    deploy/docker-compose.migrate.yml \
    deploy/config.prod.example.yaml \
    deploy/.env.prod.example \
    deploy/README.md
  echo
  echo "完成。产物:"
  ls -lh "$BUNDLE"
  echo
  echo "上传到服务器 /opt/emis 后执行:"
  echo "  tar -xzf emis-bundle-$TAG.tar.gz"
  echo "  for svc in platform emergency firstaid aesthetic forms migrate; do"
  echo "    podman build -f deploy/Dockerfile.prebuilt --build-arg SERVICE=\$svc -t emis/\$svc:$TAG ."
  echo "  done"
fi
