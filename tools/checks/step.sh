#!/usr/bin/env bash
# P1-D22：检查步骤的运行器。用法：step.sh <日志目录> <步骤名> <命令...>
# 命令的全部输出写到 <日志目录>/<步骤名>.log（并行时各步骤不串行输出），结果追加到
# <日志目录>/summary.tsv（名称、状态、秒数）。失败时打印日志末尾，退出码与命令相同。
set -uo pipefail

dir="$1"
name="$2"
shift 2
mkdir -p "${dir}"
log="${dir}/${name}.log"

start="$(date +%s)"
"$@" >"${log}" 2>&1
rc=$?
secs=$(($(date +%s) - start))

if [ "${rc}" -eq 0 ]; then
	printf '%s\tok\t%s\n' "${name}" "${secs}" >>"${dir}/summary.tsv"
	printf '[ ok ] %-22s %4ss\n' "${name}" "${secs}"
else
	printf '%s\tFAIL\t%s\n' "${name}" "${secs}" >>"${dir}/summary.tsv"
	printf '[FAIL] %-22s %4ss  日志 %s\n' "${name}" "${secs}" "${log}"
	tail -n 30 "${log}" | sed 's/^/       | /'
fi
exit "${rc}"
