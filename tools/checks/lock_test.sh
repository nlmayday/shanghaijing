#!/usr/bin/env bash
# 完整检查本机锁（lock.sh）的测试：
#   退出码不受锁影响；释放后锁目录消失；
#   两个并发调用第二个等待并打印提示、等第一个跑完才开始；
#   陈旧锁（持有者进程已不存在）被清理；
#   被 TERM 中断时释放锁并结束命令。
# 锁位置用临时目录，不碰真实的本机锁。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${root}"

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
export SHJ_CHECK_LOCK="${work}/lock"
export SHJ_CHECK_LOCK_POLL=1
lock_sh="${root}/tools/checks/lock.sh"

fail=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

# ---- 退出码与释放
"${lock_sh}" true >/dev/null 2>&1
rc=$?
if [ "${rc}" -eq 0 ] && [ ! -e "${SHJ_CHECK_LOCK}" ]; then ok "成功的命令：退出码 0，锁已释放"; else bad "成功的命令：退出码 ${rc}，锁 $(ls -d "${SHJ_CHECK_LOCK}" 2>&1)"; fi
"${lock_sh}" sh -c 'exit 7' >/dev/null 2>&1
rc=$?
if [ "${rc}" -eq 7 ] && [ ! -e "${SHJ_CHECK_LOCK}" ]; then ok "失败的命令：退出码原样返回 7，锁已释放"; else bad "失败的命令：退出码 ${rc}"; fi

# ---- 并发：第二个等待
log="${work}/order.log"
: >"${log}"
"${lock_sh}" sh -c "echo a-start >>'${log}'; sleep 3; echo a-end >>'${log}'" >/dev/null 2>&1 &
a=$!
# 等 A 真正拿到锁。
for _ in $(seq 1 50); do
	[ -s "${SHJ_CHECK_LOCK}/pid" ] && break
	sleep 0.1
done
"${lock_sh}" sh -c "echo b-start >>'${log}'; exit 3" >"${work}/b.out" 2>&1
rc_b=$?
wait "${a}"
rc_a=$?
if [ "$(tr '\n' ' ' <"${log}")" = "a-start a-end b-start " ]; then ok "并发：第二个等第一个跑完才开始"; else bad "并发：顺序是 $(tr '\n' ' ' <"${log}")"; fi
if grep -q "等待另一套检查" "${work}/b.out"; then ok "并发：第二个打印“等待另一套检查”"; else bad "并发：没有等待提示：$(cat "${work}/b.out")"; fi
if [ "${rc_a}" -eq 0 ] && [ "${rc_b}" -eq 3 ]; then ok "并发：等待不改变各自的退出码"; else bad "并发：退出码 a=${rc_a} b=${rc_b}"; fi
if [ ! -e "${SHJ_CHECK_LOCK}" ]; then ok "并发：全部结束后锁已释放"; else bad "并发：锁还在"; fi

# ---- 陈旧锁
sh -c 'exit 0' &
dead=$!
wait "${dead}"
mkdir "${SHJ_CHECK_LOCK}"
echo "${dead}" >"${SHJ_CHECK_LOCK}/pid"
"${lock_sh}" echo ran >"${work}/stale.out" 2>"${work}/stale.err"
rc=$?
if [ "${rc}" -eq 0 ] && grep -q ran "${work}/stale.out" && grep -q "陈旧" "${work}/stale.err" && [ ! -e "${SHJ_CHECK_LOCK}" ]; then
	ok "陈旧锁：持有者已不存在，清理后照常运行"
else
	bad "陈旧锁：rc=${rc} out=$(cat "${work}/stale.out") err=$(cat "${work}/stale.err")"
fi

# ---- 中断释放
"${lock_sh}" sleep 30 >/dev/null 2>&1 &
l=$!
for _ in $(seq 1 50); do
	[ -s "${SHJ_CHECK_LOCK}/pid" ] && break
	sleep 0.1
done
child="$(pgrep -P "${l}" | head -n 1)"
kill -TERM "${l}"
wait "${l}" 2>/dev/null
rc=$?
if [ "${rc}" -eq 143 ] && [ ! -e "${SHJ_CHECK_LOCK}" ]; then ok "被 TERM 中断：退出 143，锁已释放"; else bad "被 TERM 中断：rc=${rc}"; fi
if [ -n "${child}" ] && ! kill -0 "${child}" 2>/dev/null; then ok "被 TERM 中断：命令一并结束"; else bad "被 TERM 中断：命令 ${child:-?} 还在"; fi

exit "${fail}"
