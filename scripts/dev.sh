#!/usr/bin/env bash
# 文件名称：dev.sh
# 功能说明：并行启动 Tailwind、Templ 监听器和 Go 热更新服务，并在退出时清理子进程。
# Git 用户：Sigma <jeckwell@126.com>
# 记录时间：2026-07-29 03:22:48 +0800

set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
AIR_VERSION="${AIR_VERSION:-v1.65.3}"
TAILWIND_PID=""
TEMPL_PID=""

# cleanup 捕获脚本退出状态，停止 Tailwind 和 Templ 子进程，等待资源回收后使用原状态码退出。
cleanup() {
	local status=$?
	trap - EXIT INT TERM
	if [[ -n "${TAILWIND_PID}" ]]; then
		kill "${TAILWIND_PID}" 2>/dev/null || true
	fi
	if [[ -n "${TEMPL_PID}" ]]; then
		kill "${TEMPL_PID}" 2>/dev/null || true
	fi
	wait "${TAILWIND_PID}" 2>/dev/null || true
	wait "${TEMPL_PID}" 2>/dev/null || true
	exit "${status}"
}

trap cleanup EXIT INT TERM
cd "${ROOT_DIR}"

command -v templ >/dev/null 2>&1 || {
	echo "未找到 templ，请先安装：go install github.com/a-h/templ/cmd/templ@v0.3.1020" >&2
	exit 1
}

echo "[dev] 生成 Templ 初始代码"
templ generate --lazy

echo "[dev] 监听 Tailwind CSS"
(
	cd "${ROOT_DIR}/frontend"
	exec npm run css:watch
) &
TAILWIND_PID=$!

echo "[dev] 监听 Templ 模板"
templ generate --watch --lazy -path frontend/views --watch-pattern '(.+\.templ$)|(.+_templ\.txt$)' &
TEMPL_PID=$!

echo "[dev] 启动 Go 热更新服务（cmd/server 兼容入口）。多进程开发请分别运行 make run-platform/run-emergency/run-firstaid/run-aesthetic，并为各服务配置独立 DSN。"
if command -v air >/dev/null 2>&1; then
	air -c .air.toml
else
	go run "github.com/air-verse/air@${AIR_VERSION}" -c .air.toml
fi
