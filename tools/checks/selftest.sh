#!/usr/bin/env bash
# make check 的自检（P0-D01）：放进一个未格式化的 Go 文件、一个有类型错误的
# TypeScript 文件，确认 make check 用到的对应步骤分别失败；再确认干净时这两步通过。
# 放进去的文件无论成败都会删掉。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${root}"

bad_go="server/cmd/shj-check/zz_selftest_unformatted.go"
bad_ts="ops/src/zz_selftest_type_error.ts"
cleanup() { rm -f "${bad_go}" "${bad_ts}"; }
trap cleanup EXIT

fail=0
expect() {
  local want="$1" target="$2" what="$3"
  local got=0
  make -s "${target}" >/dev/null 2>&1 || got=$?
  if [[ "${want}" == pass && "${got}" -ne 0 ]] || [[ "${want}" == fail && "${got}" -eq 0 ]]; then
    echo "FAIL ${what}: make ${target} exit ${got}, want ${want}"
    fail=1
  else
    echo "ok   ${what}"
  fi
}

expect pass check-fmt "干净的 Go 代码通过格式检查"
expect pass check-ts "干净的 TypeScript 通过类型检查"

# 非 race 构建的大样本检验（//go:build !race）也要在 make check 里跑。
# 读 Makefile 的配方与步骤清单，不用 make -n：带 $(MAKE) 的配方在 -n 下也会真的执行，
# 输出还被 step.sh 写进日志（ISS-225）。
recipe_of() { awk -v t="$1" '$0 ~ "^" t ":" {on=1; next} on && /^[^\t]/ {on=0} on {print}' Makefile; }
norace_recipe="$(recipe_of check-go-norace)"
norace_dirs="$(sed -n 's/^NORACE_DIRS := //p' Makefile)"
if grep -q 'go -C .* test ' <<<"${norace_recipe}" && ! grep -q -- '-race' <<<"${norace_recipe}" \
  && grep -q 'NORACE_PKGS' <<<"${norace_recipe}" && grep -qw 'internal/rules' <<<"${norace_dirs}" \
  && recipe_of check-go-tests | grep -q 'check-go-norace'; then
  echo "ok   make check 含不带 -race 的 rules 测试"
else
  echo "FAIL make check 没有不带 -race 的 rules 测试"
  fail=1
fi

printf 'package main\nfunc  zzSelftest( ) {}\n' > "${bad_go}"
expect fail check-fmt "未格式化的 Go 文件使格式检查失败"
rm -f "${bad_go}"

printf 'export const zzSelftest: number = "not a number";\n' > "${bad_ts}"
expect fail check-ts "有类型错误的 TypeScript 文件使类型检查失败"
rm -f "${bad_ts}"

exit "${fail}"
