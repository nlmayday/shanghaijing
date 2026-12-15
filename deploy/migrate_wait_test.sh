#!/usr/bin/env bash
# deploy/migrate_wait.sh 的行为测试：用假的 docker 命令模拟迁移容器的几种结局，
# 核对“退出码 0 才算成功；超时、非 0、取不到退出码一律失败”，且每种结局都打出容器日志、删掉容器。
# 不连开发机，不需要 Docker。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="${root}/deploy/migrate_wait.sh"
fail=0
pass() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT
mkdir -p "${work}/bin"

# 假 docker：行为由 FAKE_STATUS（容器状态）与 FAKE_CODE（退出码，空表示取不到）决定；
# 每次调用记进 FAKE_LOG，供断言“删了容器”“没有用附着方式运行”。
cat >"${work}/bin/docker" <<'EOF'
#!/usr/bin/env bash
echo "$*" >>"${FAKE_LOG}"
case "$1 $2" in
  "compose run") echo "fake-container"; exit 0 ;;
  "rm -f"|"rm "*) exit 0 ;;
esac
if [[ "$1" == logs ]]; then echo "shj-gameserver migrate: fake log line"; exit 0; fi
if [[ "$1" == inspect ]]; then
  case "$*" in
    *State.Status*) echo "${FAKE_STATUS}"; exit 0 ;;
    *State.ExitCode*)
      if [[ -z "${FAKE_CODE}" ]]; then echo "Error: no such object" >&2; exit 1; fi
      echo "${FAKE_CODE}"; exit 0 ;;
  esac
fi
exit 0
EOF
chmod +x "${work}/bin/docker"

run_case() { # 名称 状态 退出码 等待秒数 → 设置 rc 与 out
  : >"${work}/log"
  set +e
  out="$(PATH="${work}/bin:${PATH}" FAKE_LOG="${work}/log" FAKE_STATUS="$2" FAKE_CODE="$3" \
    SHJ_MIGRATE_WAIT_S="$4" SHJ_MIGRATE_POLL_S=0 bash "${script}" shanghaijing 2>&1)"
  rc=$?
  set -e
}

check_common() { # 名称
  if grep -q '^logs ' "${work}/log" && [[ "${out}" == *"fake log line"* ]]; then pass "$1：容器日志留在输出里"; else bad "$1：没有打出容器日志"; fi
  if grep -q '^rm -f ' "${work}/log"; then pass "$1：删掉了迁移容器"; else bad "$1：没有删掉迁移容器"; fi
  if grep -q -- '--rm' "${work}/log" || ! grep -q '^compose run -d ' "${work}/log"; then
    bad "$1：迁移必须后台运行（compose run -d），不能用附着方式"
  else
    pass "$1：迁移后台运行，不依赖附着流"
  fi
}

run_case "成功" exited 0 5
if ((rc == 0)); then pass "退出码 0：成功"; else bad "退出码 0 却返回 ${rc}"; fi
check_common "成功"

run_case "非 0" exited 3 5
if ((rc != 0)); then pass "退出码非 0：失败"; else bad "退出码 3 却返回成功"; fi
check_common "非 0"

run_case "超时" running 0 2
if ((rc != 0)) && [[ "${out}" == *超时* ]]; then pass "超时：失败并说明超时"; else bad "容器一直不退出却没有按超时失败（rc=${rc}）"; fi
check_common "超时"

run_case "取不到退出码" exited "" 5
if ((rc != 0)); then pass "取不到退出码：失败"; else bad "取不到退出码却返回成功"; fi
check_common "取不到退出码"

set +e
PATH="${work}/bin:${PATH}" FAKE_LOG="${work}/log" FAKE_STATUS=exited FAKE_CODE=0 SHJ_MIGRATE_WAIT_S=abc \
  bash "${script}" shanghaijing >/dev/null 2>&1
rc=$?
set -e
if ((rc != 0)); then pass "等待上限不是正整数时拒绝"; else bad "SHJ_MIGRATE_WAIT_S=abc 却没有拒绝"; fi

exit "${fail}"
