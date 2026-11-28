#!/usr/bin/env bash
# P0-D13 测试先行：设计文档目录不存在时，design-check 提示先执行
# make design-link 并以非零码退出，不静默通过；交叉核对脚本的夹具测试。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
fail=0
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

if python3 -I "${root}/tools/crosscheck/test_crosscheck.py" >"${tmp}/py.log" 2>&1; then
	pass "交叉核对脚本：改动任一格报出差异并给出三方的值"
else
	cat "${tmp}/py.log"
	bad "交叉核对脚本测试"
fi
exit "${fail}"
