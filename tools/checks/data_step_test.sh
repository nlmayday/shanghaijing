#!/usr/bin/env bash
# data-check 作为检查步骤的测试（DEC-2026-153③，合同变更）：
#   完整 make check 的步骤里有 check-data；
#   check-quick 的范围计算在 data/ 有改动时给出 DATA_CHECK=1，没有时给 0；
#   quick.sh 把 DATA_CHECK=1 接到 check-data 步骤。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${root}"

fail=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

# 完整检查：check-misc 的步骤清单含 data，check-data 目标跑 data-check。
misc_plan="$(make -n check-misc 2>/dev/null || true)"
if grep -Eq 'for t in [a-z ]* data;' <<<"${misc_plan}"; then
	ok "make check 的 check-misc 组含 data 步骤"
else
	bad "make check 的 check-misc 组没有 data 步骤"
fi
data_plan="$(make -n check-data 2>/dev/null || true)"
if grep -q 'shj-cfg check' <<<"${data_plan}"; then
	ok "check-data 运行 shj-cfg check"
else
	bad "check-data 没有运行 shj-cfg check"
fi

# check-quick：范围计算。
files="$(mktemp)"
trap 'rm -f "${files}"' EXIT
scope_of() { go -C server run ./cmd/shj-check scope -repo .. -files "${files}"; }

printf 'data/config/skill/skills.yaml\n' >"${files}"
scope_data="$(scope_of)"
if grep -qx 'DATA_CHECK=1' <<<"${scope_data}"; then
	ok "data/ 有改动时 check-quick 跑 data-check"
else
	bad "data/ 有改动，范围没有给出 DATA_CHECK=1"
fi

printf 'docs/tasks/P1/D.md\n' >"${files}"
scope_docs="$(scope_of)"
if grep -qx 'DATA_CHECK=0' <<<"${scope_docs}"; then
	ok "data/ 没有改动时 check-quick 不跑 data-check"
else
	bad "data/ 没有改动，范围却没有给出 DATA_CHECK=0"
fi

# quick.sh 把范围结果接到步骤上。
if grep -q 'targets+=(check-data)' tools/checks/quick.sh && grep -q 'DATA_CHECK=' tools/checks/quick.sh; then
	ok "quick.sh 按 DATA_CHECK 加入 check-data"
else
	bad "quick.sh 没有按 DATA_CHECK 加入 check-data"
fi

# P1-D17：试验场用例执行在完整检查里，check-quick 在 Go 或 data/ 有改动时跑。
if grep -Eq 'for t in [a-z ]* cases [a-z ]*;' <<<"${misc_plan}" && grep -q 'shj-cases' <<<"$(make -n check-cases 2>/dev/null || true)"; then
	ok "make check 的 check-misc 组含 cases 步骤（shj-cases）"
else
	bad "make check 的 check-misc 组没有 cases 步骤"
fi
if grep -q 'targets+=(check-cases)' tools/checks/quick.sh; then
	ok "quick.sh 加入 check-cases"
else
	bad "quick.sh 没有加入 check-cases"
fi

exit "${fail}"
