#!/usr/bin/env bash
# EMIS 服务间 mTLS 证书轮换：检查服务证书剩余天数，少于阈值（默认 14 天）
# 时备份旧证书并重签（保留现有 CA，只换 platform/emergency/firstaid/aesthetic/forms
# 五张服务证书，有效期 90 天，与 gen-mtls-certs.sh 一致）。
#
# 用法:
#   ./renew-mtls-certs.sh [certs目录]            # 默认 ./certs，需要时自动轮换
#   ./renew-mtls-certs.sh --check-only [目录]    # 只检查不轮换；需轮换时退出码 3
# 环境变量:
#   RENEW_THRESHOLD_DAYS=14   剩余天数低于此值触发轮换
#   FORCE_RENEW=1             不看天数，强制轮换
#
# 轮换后必须逐服务重启容器加载新证书（脚本只打印命令，不自动重启）：
#   podman compose --env-file .env.prod -f docker-compose.prod.yml restart
# 建议 cron 每周检查一次，见 deploy/README.md 第 9 节。
set -euo pipefail

CHECK_ONLY=0
CERT_DIR="./certs"
for arg in "$@"; do
  case "$arg" in
    --check-only) CHECK_ONLY=1 ;;
    *) CERT_DIR="$arg" ;;
  esac
done
THRESHOLD_DAYS="${RENEW_THRESHOLD_DAYS:-14}"
SERVICES="platform emergency firstaid aesthetic forms"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

if [ ! -f "$CERT_DIR/ca.crt" ] || [ ! -f "$CERT_DIR/ca.key" ]; then
  echo "错误: $CERT_DIR 下缺少 ca.crt/ca.key，无法保留 CA 重签；首次部署请先跑 gen-mtls-certs.sh" >&2
  exit 1
fi

# 输出证书剩余整天数（已过期为负数）；解析失败输出空。
days_left() {
  local end epoch now
  end="$(openssl x509 -in "$1" -noout -enddate 2>/dev/null | cut -d= -f2-)" || return 0
  # GNU date（服务器 Linux）优先，macOS BSD date 兜底。
  epoch="$(date -d "$end" +%s 2>/dev/null || date -j -f '%b %d %T %Y %Z' "$end" +%s 2>/dev/null || true)"
  [ -n "$epoch" ] || return 0
  now="$(date +%s)"
  echo $(( (epoch - now) / 86400 ))
}

NEED_RENEW=0
[ "${FORCE_RENEW:-0}" = "1" ] && NEED_RENEW=1

ca_days="$(days_left "$CERT_DIR/ca.crt")"
echo "ca: 剩余 ${ca_days:-未知} 天（CA 有效期 3650 天，临近到期需整套重建并逐服务换信任）"
if [ -n "$ca_days" ] && [ "$ca_days" -lt 365 ]; then
  echo "警告: CA 剩余不足 365 天，请规划整套证书重建，本脚本不会自动换 CA" >&2
fi

for svc in $SERVICES; do
  crt="$CERT_DIR/$svc.crt"
  if [ ! -f "$crt" ] || [ ! -f "$CERT_DIR/$svc.key" ]; then
    echo "$svc: 证书或私钥缺失，需要轮换"
    NEED_RENEW=1
    continue
  fi
  days="$(days_left "$crt")"
  echo "$svc: 剩余 ${days:-未知} 天（$(openssl x509 -in "$crt" -noout -enddate | cut -d= -f2-) 到期）"
  # 用 openssl checkend 做权威判断（不依赖 date 解析）：阈值内到期即轮换。
  if ! openssl x509 -in "$crt" -noout -checkend $((THRESHOLD_DAYS * 86400)) >/dev/null 2>&1; then
    NEED_RENEW=1
  fi
done

if [ "$NEED_RENEW" -eq 0 ]; then
  echo "全部服务证书剩余天数 >= $THRESHOLD_DAYS 天，无需轮换。"
  exit 0
fi

if [ "$CHECK_ONLY" -eq 1 ]; then
  echo "需要轮换（--check-only，未执行）。去掉 --check-only 重跑即可自动备份并重签。"
  exit 3
fi

BACKUP_DIR="$CERT_DIR/backup-$(date +%Y%m%d%H%M%S)"
mkdir -p "$BACKUP_DIR"
for svc in $SERVICES; do
  [ -f "$CERT_DIR/$svc.crt" ] && cp -p "$CERT_DIR/$svc.crt" "$BACKUP_DIR/"
  [ -f "$CERT_DIR/$svc.key" ] && cp -p "$CERT_DIR/$svc.key" "$BACKUP_DIR/"
done
cp -p "$CERT_DIR/ca.crt" "$BACKUP_DIR/"
chmod 700 "$BACKUP_DIR"
echo "旧证书已备份到 $BACKUP_DIR（确认新证书可用一周后再删）"

# 重签：优先复用同目录 gen-mtls-certs.sh（ca.key 已存在时它保留 CA，
# 只重签四张服务证书）；脚本被单独拷走时走内嵌的同一逻辑。
if [ -x "$SCRIPT_DIR/gen-mtls-certs.sh" ]; then
  "$SCRIPT_DIR/gen-mtls-certs.sh" "$CERT_DIR"
else
  (
    cd "$CERT_DIR"
    for svc in $SERVICES; do
      openssl genrsa -out "$svc.key" 2048
      openssl req -new -key "$svc.key" -subj "/CN=emis-$svc.internal" -out "$svc.csr"
      printf 'subjectAltName=DNS:emis-%s.internal,DNS:%s,DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth,clientAuth\n' "$svc" "$svc" > "$svc.ext"
      openssl x509 -req -in "$svc.csr" -CA ca.crt -CAkey ca.key -CAcreateserial \
        -days 90 -sha256 -extfile "$svc.ext" -out "$svc.crt"
      rm -f "$svc.csr" "$svc.ext"
      chmod 600 "$svc.key"
      echo "$svc: $(openssl x509 -in "$svc.crt" -noout -enddate)"
    done
  )
fi

echo ""
echo "轮换完成（CA 未变）。新证书需重启容器才生效，在部署目录执行："
echo "  chown -R 10001:10001 $CERT_DIR   # 容器以 uid 10001 运行（root 执行时需要）"
echo "  podman compose --env-file .env.prod -f docker-compose.prod.yml restart"
echo "重启后逐端口 curl /healthz 验证；异常时把 $BACKUP_DIR 里的旧证书拷回再重启回滚。"
