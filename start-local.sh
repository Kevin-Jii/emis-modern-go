#!/usr/bin/env bash
# EMIS 本地一键启动：后端五服务 + 前端五应用
# 用法：./start-local.sh [backend|frontend|all]（默认 all），Ctrl+C 全部停止
set -u

BACKEND_DIR="/Volumes/Application projects/project/emis-Unified-go"
FRONTEND_DIR="/Volumes/Application projects/project/modern-monorepo"
LOG_DIR="$BACKEND_DIR/.local-logs"
MODE="${1:-all}"
mkdir -p "$LOG_DIR"

PIDS=()
cleanup() {
  echo
  echo "停止全部服务..."
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" 2>/dev/null
  done
  wait 2>/dev/null
  echo "已停止"
}
trap cleanup INT TERM

start_backend() {
  local name="$1" port="$2"
  if lsof -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; then
    echo "跳过 $name：端口 $port 已被占用"
    return
  fi
  (cd "$BACKEND_DIR" && go run "./cmd/$name") >"$LOG_DIR/$name.log" 2>&1 &
  PIDS+=($!)
  echo "启动 $name（:$port）日志 .local-logs/$name.log"
}

wait_health() {
  local name="$1" port="$2"
  for _ in $(seq 1 30); do
    if curl -sf "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
      echo "  $name 就绪 http://127.0.0.1:$port/healthz"
      return
    fi
    sleep 1
  done
  echo "  $name 30 秒未就绪，看日志：tail -f $LOG_DIR/$name.log"
}

if [ "$MODE" = "all" ] || [ "$MODE" = "backend" ]; then
  if [ ! -f "$BACKEND_DIR/config/config.yaml" ]; then
    echo "警告：缺 $BACKEND_DIR/config/config.yaml，后端可能起不来"
  fi
  start_backend platform 8921
  wait_health platform 8921
  start_backend emergency 8922
  start_backend firstaid 8923
  start_backend aesthetic 8924
  start_backend forms 8900
  wait_health emergency 8922
  wait_health firstaid 8923
  wait_health aesthetic 8924
  wait_health forms 8900
fi

if [ "$MODE" = "all" ] || [ "$MODE" = "frontend" ]; then
  (cd "$FRONTEND_DIR" && pnpm dev) >"$LOG_DIR/frontend.log" 2>&1 &
  PIDS+=($!)
  echo "启动前端五应用：急诊/平台 8706，远程医生 8710，急救 8711，动态表单 8712，医美 8713"
  echo "前端日志 .local-logs/frontend.log"
fi

echo
echo "全部已拉起，Ctrl+C 停止。平台入口 http://localhost:8706"
wait
