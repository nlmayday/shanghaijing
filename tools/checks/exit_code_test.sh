#!/usr/bin/env bash
# 检查失败必须以非 0 退出的回归测试。
#   summary.sh：summary.tsv 里有任一 FAIL、或没有任何记录时返回非 0；全 ok 时返回 0。
#   make check：用假步骤替换真实检查组，任一步失败整体非 0，全过为 0。
#   make check-quick（quick.sh）：用假 make 顶替真实步骤，步骤失败非 0，全过为 0。
# 不跑真实检查，几秒内完成。
# 注意：调用方把 make check 接管道（make check | tail）得到的是 tail 的退出码，不是 make 的。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${root}"

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

fail=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }
# expect <期望 zero|nonzero> <说明> <命令...>
expect() {
	local want="$1" what="$2"
	shift 2
	local rc=0
	"$@" >/dev/null 2>&1 || rc=$?
	if { [ "${want}" = zero ] && [ "${rc}" -eq 0 ]; } || { [ "${want}" = nonzero ] && [ "${rc}" -ne 0 ]; }; then
		ok "${what}"
	else
		bad "${what}（退出码 ${rc}，期望 ${want}）"
	fi
}

# ---- summary.sh
sdir="${work}/summary"
mkdir -p "${sdir}"
: >"${sdir}/summary.tsv"
expect nonzero "summary.sh：没有任何记录返回非 0" tools/checks/summary.sh "${sdir}"
printf 'a\tok\t1\nb\tok\t2\n' >"${sdir}/summary.tsv"
expect zero "summary.sh：全部 ok 返回 0" tools/checks/summary.sh "${sdir}"
printf 'a\tok\t1\nb\tFAIL\t2\n' >"${sdir}/summary.tsv"
expect nonzero "summary.sh：有一个 FAIL 返回非 0" tools/checks/summary.sh "${sdir}"

# ---- make check：假步骤替换真实检查组
wrapper="${work}/fake.mk"
cat >"${wrapper}" <<EOF
include ${root}/Makefile
gen-ensure:
	@true
check-go-lint:
	@\$(STEP) fake-lint true
check-go-tests:
	@\$(STEP) fake-tests true
check-web:
	@\$(STEP) fake-web true
check-misc:
	@\$(STEP) fake-misc \$(FAKE_MISC_CMD)
check-bench:
	@true
check-persist:
	@true
EOF
run_check() {
	SHJ_CHECK_LOCK="${work}/lock" make -s -f "${wrapper}" check MAKE="make -f ${wrapper}" CHECK_LOG_DIR="${work}/logs" FAKE_MISC_CMD="$1"
}
expect nonzero "make check：一个步骤失败时整体非 0" run_check false
expect zero "make check：全部步骤通过时为 0" run_check true

# ---- make check-quick：假 make 顶替真实步骤
fakebin="${work}/bin"
mkdir -p "${fakebin}"
cat >"${fakebin}/make" <<'EOF'
#!/usr/bin/env bash
# 假 make：记一条汇总记录，按 FAKE_MAKE_RC 退出。
mkdir -p "${QUICK_LOG_DIR}"
printf 'fake\tok\t0\n' >>"${QUICK_LOG_DIR}/summary.tsv"
exit "${FAKE_MAKE_RC:-0}"
EOF
chmod +x "${fakebin}/make"
# 日志目录指到临时目录：本测试可能在 make check 里跑，不能清掉它正在用的 reports/check-logs。
run_quick() {
	PATH="${fakebin}:${PATH}" BASE_REF=HEAD FAKE_MAKE_RC="$1" QUICK_LOG_DIR="${work}/quicklogs" tools/checks/quick.sh
}
expect nonzero "check-quick：步骤失败时整体非 0" run_quick 1
expect zero "check-quick：步骤通过时为 0" run_quick 0

# ---- 覆盖率（DEC-2026-172）：日常 check-cover 只报告、不改退出码；门禁（COVER_STRICT=1，make check-gate）强制。
# CHECK=false 顶替 shj-check，模拟“覆盖率不达标”。
expect zero "check-cover：日常只报告，不达标也为 0" make -s check-cover CHECK=false
expect nonzero "check-cover：门禁模式不达标时非 0" make -s check-cover CHECK=false COVER_STRICT=1
expect zero "check-cover：门禁模式达标时为 0" make -s check-cover CHECK=true COVER_STRICT=1

exit "${fail}"
