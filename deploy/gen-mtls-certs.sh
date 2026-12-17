#!/usr/bin/env bash
# 生成 EMIS 服务间 mTLS 内部 CA 与每服务证书（90 天）。
# 用法: ./gen-mtls-certs.sh [输出目录]，默认 ./certs
# 轮换: 到期前重跑本脚本生成新证书，逐服务重启后删除旧 CA 信任。
set -euo pipefail
OUT="${1:-./certs}"
mkdir -p "$OUT"
cd "$OUT"

if [ ! -f ca.key ]; then
  openssl genrsa -out ca.key 4096
  openssl req -x509 -new -nodes -key ca.key -sha256 -days 3650 \
    -subj "/CN=emis-internal-ca" -out ca.crt
fi

for svc in platform emergency firstaid aesthetic forms; do
  openssl genrsa -out "$svc.key" 2048
  openssl req -new -key "$svc.key" -subj "/CN=emis-$svc.internal" -out "$svc.csr"
  printf 'subjectAltName=DNS:emis-%s.internal,DNS:%s,DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth,clientAuth\n' "$svc" "$svc" > "$svc.ext"
  openssl x509 -req -in "$svc.csr" -CA ca.crt -CAkey ca.key -CAcreateserial \
    -days 90 -sha256 -extfile "$svc.ext" -out "$svc.crt"
  rm -f "$svc.csr" "$svc.ext"
  chmod 600 "$svc.key"
  echo "$svc: $(openssl x509 -in "$svc.crt" -noout -enddate)"
done
chmod 600 ca.key
echo "证书已生成到 $OUT（ca.key 妥善保管，不要进镜像/仓库）"
