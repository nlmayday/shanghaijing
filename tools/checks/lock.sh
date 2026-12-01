#!/usr/bin/env bash
# 完整检查的本机锁：同一台机器同一时间只跑一套完整 make check，后来的排队。
# 用法：lock.sh <命令...>      拿到锁后运行命令，退出码与命令相同（锁不改变它）。
#
# macOS 没有 flock，用 mkdir 的原子性做锁：锁是一个目录，里面的 pid 文件写着持有者
# （本脚本）的进程号。放在仓库外的固定位置，所有 worktree 共享；SHJ_CHECK_LOCK 可改
# 位置（脚本测试用）。持有者进程已不存在（被 kill -9、断电重启）就视为陈旧锁，清掉后重试。
# 正常退出、出错、Ctrl-C、被 TERM 都会释放，并一并结束正在跑的命令。
# check-quick 不经过这里，不加锁。
set -uo pipefail

lock="${SHJ_CHECK_LOCK:-${TMPDIR:-/tmp}/shj-check.lock}"
lock="${lock%/}"
poll="${SHJ_CHECK_LOCK_POLL:-1}"

holder() { cat "${lock}/pid" 2>/dev/null || true; }
alive() { [ -n "$1" ] && kill -0 "$1" 2>/dev/null; }

# 清掉陈旧锁：先改名再删，两个清理者里只有一个改名成功，不会误删别人刚建的新锁目录。
reap_stale() {
	local seen="$1" moved="${lock}.stale.$$"
	if mv "${lock}" "${moved}" 2>/dev/null; then
		# 改名时锁若已换成活着的新持有者，原样放回去。
		local now
		now="$(cat "${moved}/pid" 2>/dev/null || true)"
		if alive "${now}" && [ "${now}" != "${seen}" ]; then
			mv "${moved}" "${lock}" 2>/dev/null || rm -rf "${moved}"
		else
			rm -rf "${moved}"
			echo "检查锁：清理陈旧的锁（持有者 ${seen:-未知} 已不存在）" >&2
		fi
	fi
}

acquire() {
	local waited=0 noted=0 pid missing=0
	while ! mkdir "${lock}" 2>/dev/null; do
		pid="$(holder)"
		if [ -z "${pid}" ]; then
			# 持有者刚 mkdir、还没写 pid；久等不到就当陈旧。
			missing=$((missing + 1))
			if [ "${missing}" -gt 5 ]; then
				reap_stale ""
				missing=0
			fi
		elif ! alive "${pid}"; then
			reap_stale "${pid}"
			continue
		else
			missing=0
		fi
		if [ "${noted}" -eq 0 ] || [ $((waited - noted)) -ge 30 ]; then
			echo "等待另一套检查（持有者进程 ${pid:-未知}，锁 ${lock}）……" >&2
			noted="${waited}"
		fi
		sleep "${poll}"
		waited=$((waited + poll))
	done
	echo "$$" >"${lock}/pid"
}

child=""
release() {
	if [ -n "${child}" ] && kill -0 "${child}" 2>/dev/null; then
		kill "${child}" 2>/dev/null || true
		wait "${child}" 2>/dev/null || true
	fi
	if [ "$(holder)" = "$$" ]; then
		rm -rf "${lock}"
	fi
}
trap release EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

acquire
"$@" &
child=$!
wait "${child}"
rc=$?
child=""
exit "${rc}"
