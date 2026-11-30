#!/usr/bin/env bash
# P1-D22：汇总 step.sh 写下的 summary.tsv。用法：summary.sh <日志目录>
# 逐步骤列出状态与用时；有失败步骤时单独列出并以 1 退出。没有任何记录也算失败
# （说明检查没有真正运行）。
set -uo pipefail

dir="$1"
file="${dir}/summary.tsv"
if [ ! -s "${file}" ]; then
	echo "检查汇总：没有任何步骤记录（${file}）"
	exit 1
fi

echo "---- 检查汇总（日志在 ${dir}/）"
sort "${file}" | awk -F'\t' '{ printf "  %-6s %-22s %4ss\n", $2, $1, $3 }'
failed="$(awk -F'\t' '$2 == "FAIL" { print $1 }' "${file}")"
if [ -n "${failed}" ]; then
	echo "失败的步骤："
	echo "${failed}" | sed 's/^/  - /'
	exit 1
fi
