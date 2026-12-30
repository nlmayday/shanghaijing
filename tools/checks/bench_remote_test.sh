#!/usr/bin/env bash
# check-bench 的跑法脚本（bench_remote.sh）的跳过行为测试，不连真实开发机：
#   没设 SHJ_DEV_HOST、ssh 连不上、开发机不是 linux/arm64 都以 10（跳过）退出；
#   make check-bench 遇到跳过时退出 0 并打印“跳过”。
# 用假的 ssh 顶替真实的；不编译、不拷文件，几秒内完成。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${root}"
work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

fail=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

mkdir -p "${work}/down" "${work}/amd"
printf '#!/bin/sh\nexit 255\n' >"${work}/down/ssh"
printf '#!/bin/sh\necho linux/amd64\n' >"${work}/amd/ssh"
chmod +x "${work}/down/ssh" "${work}/amd/ssh"

# expect_skip <说明> <环境前缀...>：脚本退出 10 且输出含“跳过”
expect_skip() {
	local what="$1"
	shift
	local out rc=0
	out="$(env "$@" tools/checks/bench_remote.sh "${work}/bench.txt" 2>&1)" || rc=$?
	if [ "${rc}" -eq 10 ] && grep -q '跳过' <<<"${out}"; then ok "${what}"; else bad "${what}（退出码 ${rc}）：${out}"; fi
}
expect_skip "没设 SHJ_DEV_HOST 跳过" SHJ_DEV_HOST=
expect_skip "ssh 连不上跳过" SHJ_DEV_HOST=fake PATH="${work}/down:${PATH}"
expect_skip "开发机不是 linux/arm64 跳过" SHJ_DEV_HOST=fake PATH="${work}/amd:${PATH}"

# make check-bench：跳过时退出 0
rc=0
out="$(PATH="${work}/down:${PATH}" make -s check-bench SHJ_DEV_HOST=fake 2>&1)" || rc=$?
if [ "${rc}" -eq 0 ] && grep -q '跳过' <<<"${out}"; then ok "make check-bench 跳过时退出 0"; else bad "make check-bench 跳过（退出码 ${rc}）：${out}"; fi

# make check-persist（P2-B04）：没设 SHJ_DEV_HOST 或开发机库不通时跳过并退出 0
rc=0
out="$(make -s check-persist SHJ_DEV_HOST= 2>&1)" || rc=$?
if [ "${rc}" -eq 0 ] && grep -q '跳过' <<<"${out}"; then ok "make check-persist 无开发机时跳过、退出 0"; else bad "make check-persist 跳过（退出码 ${rc}）：${out}"; fi

# 不合法的主机名被拒绝（它会进远端命令）。
rc=0
SHJ_DEV_HOST='a;b' tools/checks/bench_remote.sh "${work}/bench.txt" >/dev/null 2>&1 || rc=$?
if [ "${rc}" -eq 2 ]; then ok "不合法的 SHJ_DEV_HOST 被拒绝"; else bad "不合法的 SHJ_DEV_HOST（退出码 ${rc}）"; fi

exit "${fail}"
