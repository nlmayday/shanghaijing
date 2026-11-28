#!/usr/bin/env bash
# P0-D13 测试先行：设计文档目录不存在时，design-check 提示先执行
# make design-link 并以非零码退出，不静默通过；交叉核对脚本的夹具测试。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
fail=0
# P0-D16：测试不得改写仓库里真实的 reports/design-check.md（与 make check 其他步骤并行时别人会读到）。
snap() { if [ -e "${root}/reports/design-check.md" ]; then cksum <"${root}/reports/design-check.md"; stat -f %m "${root}/reports/design-check.md" 2>/dev/null || stat -c %Y "${root}/reports/design-check.md"; else echo absent; fi; }
before="$(snap)"
pass() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

set +e
out="$(SHJ_ROOT="${tmp}" "${root}/tools/crosscheck/design_check.sh" 2>&1)"
code=$?
set -e
if [ "${code}" -ne 0 ] && grep -q "make design-link" <<<"${out}"; then
	pass "没有设计文档目录时 design-check 提示 make design-link 并以非零码退出"
else
	bad "没有设计文档目录时 design-check 退出码 ${code}，输出：${out}"
fi

# DEC-2026-088：校验脚本不进 git，找不到它时跳过该部分并提示，不让命令失败。
# 只在有设计文档目录的开发机上演练（持续集成里没有 design/）。
if [ -d "${root}/design" ]; then
	set +e
	out="$(SHJ_REPORTS="${tmp}/reports" SHJ_VALIDATOR="${tmp}/no_such_validator.py" "${root}/tools/crosscheck/design_check.sh" 2>&1)"
	code=$?
	set -e
	if [ "${code}" -eq 0 ] && grep -q "跳过" <<<"${out}"; then
		pass "找不到设计文档校验脚本时 design-check 跳过该部分、提示并以零码退出"
	else
		bad "找不到校验脚本时 design-check 退出码 ${code}，输出：${out}"
	fi
else
	echo "skip 找不到校验脚本的演练：没有设计文档目录"
fi

if python3 -I "${root}/tools/crosscheck/test_crosscheck.py" >"${tmp}/py.log" 2>&1; then
	pass "交叉核对脚本：改动任一格报出差异并给出三方的值"
else
	cat "${tmp}/py.log"
	bad "交叉核对脚本测试"
fi
if [ "$(snap)" = "${before}" ]; then
	pass "测试跑完后真实的 reports/design-check.md 内容与修改时间不变"
else
	bad "测试改写了真实的 reports/design-check.md"
fi
exit "${fail}"
