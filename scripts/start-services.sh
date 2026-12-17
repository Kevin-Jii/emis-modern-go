#!/usr/bin/env bash
# 文件名称：start-services.sh
# 功能说明：一键启动平台、急诊、急救、医美、动态表单五个本地进程，Ctrl+C 或执行 stop 时一并停止。
# Git 用户：Sigma <jeckwell@126.com>
# 记录时间：2026-11-16 21:44:39 +0800

set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_DIR="${ROOT_DIR}/tmp/services"
SERVICES=(platform emergency firstaid aesthetic forms)
PORTS=(8921 8922 8923 8924 8900)
PIDS=()
STARTED=0

# usage 打印脚本用法。
usage() {
	echo "usage: $0 [start|stop|status]" >&2
}

# is_listening 判断本地 TCP 端口是否已有进程在监听。
is_listening() {
	lsof -nP -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
}

# listening_pids 返回指定端口上的监听进程 PID。
listening_pids() {
	lsof -nP -tiTCP:"$1" -sTCP:LISTEN 2>/dev/null || true
}

# service_index 按服务名返回数组下标，未知服务时返回 255。
service_index() {
	local i
	for i in "${!SERVICES[@]}"; do
		if [[ "${SERVICES[$i]}" == "$1" ]]; then
			echo "$i"
			return 0
		fi
	done
	return 255
}

# stop_pid 向指定进程发送 TERM，短暂等待后必要时再发 KILL。
stop_pid() {
	local pid="$1"
	local label="$2"
	if ! kill -0 "${pid}" 2>/dev/null; then
		return 0
	fi
	kill "${pid}" 2>/dev/null || true
	local i
	for i in 1 2 3 4 5 6 7 8 9 10; do
		if ! kill -0 "${pid}" 2>/dev/null; then
			echo "[services] 已停止 ${label} (pid ${pid})"
			return 0
		fi
		sleep 0.2
	done
	kill -9 "${pid}" 2>/dev/null || true
	echo "[services] 已强制停止 ${label} (pid ${pid})"
}

# stop_services 根据 pid 文件和端口，停止本脚本拉起的五个服务。
stop_services() {
	local i svc port pidfile pid listener
	mkdir -p "${RUN_DIR}"
	for i in "${!SERVICES[@]}"; do
		svc="${SERVICES[$i]}"
		port="${PORTS[$i]}"
		pidfile="${RUN_DIR}/${svc}.pid"
		if [[ -f "${pidfile}" ]]; then
			pid="$(tr -d '[:space:]' < "${pidfile}")"
			if [[ -n "${pid}" ]]; then
				stop_pid "${pid}" "${svc}"
			fi
			rm -f "${pidfile}"
		fi
		for listener in $(listening_pids "${port}"); do
			stop_pid "${listener}" "${svc}:${port}"
		done
	done
}

# print_status 打印五个服务的监听状态。
print_status() {
	local i svc port
	for i in "${!SERVICES[@]}"; do
		svc="${SERVICES[$i]}"
		port="${PORTS[$i]}"
		if is_listening "${port}"; then
			echo "[services] ${svc}  127.0.0.1:${port}  运行中"
		else
			echo "[services] ${svc}  127.0.0.1:${port}  未启动"
		fi
	done
}

# cleanup 在脚本退出或收到中断时，停止本次启动的子进程。
cleanup() {
	local status=$?
	trap - EXIT INT TERM
	if [[ "${STARTED}" -eq 1 ]]; then
		local pid
		for pid in "${PIDS[@]+"${PIDS[@]}"}"; do
			if [[ -n "${pid}" ]]; then
				kill "${pid}" 2>/dev/null || true
			fi
		done
		for pid in "${PIDS[@]+"${PIDS[@]}"}"; do
			if [[ -n "${pid}" ]]; then
				wait "${pid}" 2>/dev/null || true
			fi
		done
		echo "[services] 五个服务已全部停止"
	fi
	exit "${status}"
}

# wait_for_health 等待服务的 /healthz 返回成功，超时则打印日志并失败。
wait_for_health() {
	local svc="$1"
	local port="$2"
	local pid="$3"
	local log="${RUN_DIR}/${svc}.log"
	local i
	for i in $(seq 1 60); do
		if ! kill -0 "${pid}" 2>/dev/null; then
			echo "[services] ${svc} 启动失败，最近日志：" >&2
			tail -n 40 "${log}" >&2 || true
			return 1
		fi
		if curl -sf --max-time 1 "http://127.0.0.1:${port}/healthz" >/dev/null 2>&1; then
			echo "[services] ${svc} 已启动  http://127.0.0.1:${port}/healthz"
			return 0
		fi
		sleep 0.5
	done
	echo "[services] ${svc} 等待健康检查超时，最近日志：" >&2
	tail -n 40 "${log}" >&2 || true
	return 1
}

# start_services 编译并以前台方式拉起五个服务，按 Ctrl+C 结束。
start_services() {
	local i svc port occupied pid
	mkdir -p "${RUN_DIR}"
	cd "${ROOT_DIR}"

	occupied=""
	for i in "${!SERVICES[@]}"; do
		port="${PORTS[$i]}"
		if is_listening "${port}"; then
			occupied="${occupied} ${SERVICES[$i]}:${port}"
		fi
	done
	if [[ -n "${occupied}" ]]; then
		echo "[services] 端口已被占用:${occupied}" >&2
		echo "[services] 可先执行：$0 stop" >&2
		exit 1
	fi

	echo "[services] 正在编译五个服务"
	for svc in "${SERVICES[@]}"; do
		echo "[services] 编译 ${svc}"
		go build -o "${RUN_DIR}/${svc}" "./cmd/${svc}"
	done

	trap cleanup EXIT INT TERM
	STARTED=1
	for i in "${!SERVICES[@]}"; do
		svc="${SERVICES[$i]}"
		port="${PORTS[$i]}"
		: > "${RUN_DIR}/${svc}.log"
		"${RUN_DIR}/${svc}" >> "${RUN_DIR}/${svc}.log" 2>&1 &
		pid=$!
		PIDS+=("${pid}")
		echo "${pid}" > "${RUN_DIR}/${svc}.pid"
		echo "[services] 已拉起 ${svc} (pid ${pid})"
	done

	for i in "${!SERVICES[@]}"; do
		wait_for_health "${SERVICES[$i]}" "${PORTS[$i]}" "${PIDS[$i]}"
	done

	echo "[services] 五个服务已全部就绪。按 Ctrl+C 停止。"
	echo "[services] 日志目录：${RUN_DIR}"
	while true; do
		for i in "${!PIDS[@]}"; do
			pid="${PIDS[$i]}"
			if ! kill -0 "${pid}" 2>/dev/null; then
				echo "[services] ${SERVICES[$i]} 已退出，最近日志：" >&2
				tail -n 40 "${RUN_DIR}/${SERVICES[$i]}.log" >&2 || true
				exit 1
			fi
		done
		sleep 1
	done
}

case "${1:-start}" in
	start)
		start_services
		;;
	stop)
		stop_services
		;;
	status)
		print_status
		;;
	-h|--help|help)
		usage
		exit 0
		;;
	*)
		usage
		exit 2
		;;
esac
