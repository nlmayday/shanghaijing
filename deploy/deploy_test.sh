#!/usr/bin/env bash
# P0-D02 的脚本测试：部署脚本的演练模式打印出的全部端口都在 18000–18999 之间，
# 且与 deploy/PORTS.md 的 P0 行一致（同一端口、同一服务）。演练模式不连开发机。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fail=0
pass() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

out="$(SHJ_DEV_HOST=devhost.invalid "${root}/deploy/deploy.sh" --dry-run)"
if [[ "${out}" == *devhost.invalid* ]]; then pass "演练模式读 SHJ_DEV_HOST"; else bad "演练模式没有显示 SHJ_DEV_HOST"; fi

# 演练输出里的端口行：port <端口> <服务键>
printed="$(sed -n 's/^port \([0-9]*\) \([a-z-]*\)$/\1 \2/p' <<<"${out}" | sort)"
if [[ -z "${printed}" ]]; then bad "演练模式没有打印端口"; fi
while read -r port _; do
  [[ -z "${port}" ]] && continue
  if (( port < 18000 || port > 18999 )); then bad "端口 ${port} 不在 18000–18999"; fi
done <<<"${printed}"

# PORTS.md 的 P0 行：| 端口 | 服务（含 `key` 标记） | P0 |
expected="$(sed -n 's/^| *\([0-9]*\) *|.*<!-- *\([a-z-]*\) *-->.*| *P0 *|$/\1 \2/p' "${root}/deploy/PORTS.md" | sort)"
if [[ -z "${expected}" ]]; then bad "PORTS.md 里没有带服务键的 P0 行"; fi
if [[ "${printed}" == "${expected}" ]]; then
  pass "演练端口与 PORTS.md 的 P0 行一致"
else
  bad "演练端口与 PORTS.md 不一致"
  diff <(echo "${printed}") <(echo "${expected}") || true
fi

# 第二套栈整体偏移 100（PORTS.md 末段）
shifted="$(SHJ_DEV_HOST=devhost.invalid SHJ_STACK=1 "${root}/deploy/deploy.sh" --dry-run | sed -n 's/^port \([0-9]*\) .*/\1/p' | sort -n | head -1)"
if [[ "${shifted}" == 18100 ]]; then pass "SHJ_STACK=1 时端口整体偏移 100"; else bad "SHJ_STACK=1 的最小端口是 ${shifted}，应为 18100"; fi

if SHJ_DEV_HOST= "${root}/deploy/deploy.sh" --dry-run >/dev/null 2>&1; then bad "没有 SHJ_DEV_HOST 时没有拒绝"; else pass "没有 SHJ_DEV_HOST 时拒绝"; fi

exit "${fail}"
