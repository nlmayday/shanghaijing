#!/usr/bin/env bash
# ensure.sh 的测试：生成代码与依赖过期自动检测。
#   改动一个 proto 后判为过期并重新生成；没改动时不重复生成；戳文件缺失视为过期；
#   锁文件变了或 node_modules 缺失时重新安装；已安装且一致时不安装；
#   依赖先于生成；make gen、check、check-quick、check-main 都经由 gen-ensure。
# 在临时目录里用假的生成、安装命令，不跑真实 buf 与 pnpm，几秒内完成。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="${root}/tools/checks/ensure.sh"

work="$(mktemp -d)"
trap 'rm -rf "${work}"' EXIT

fail=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }
check() { # check <说明> <条件命令...>
	local what="$1"
	shift
	if "$@"; then ok "${what}"; else bad "${what}"; fi
}
count() { # count <文件>：文件里的行数，没有文件为 0
	if [ -f "$1" ]; then wc -l <"$1" | tr -d ' '; else echo 0; fi
}

# 一个最小的仓库根：proto、buf 配置、锁文件、三处生成目录、node_modules。
proj="${work}/proj"
mkdir -p "${proj}/proto/shj/v1" "${proj}/server/internal/gen/pb" "${proj}/ops/src/gen/shj" "${proj}/web" "${proj}/node_modules"
printf 'syntax = "proto3";\nmessage A {}\n' >"${proj}/proto/shj/v1/a.proto"
printf 'version: v2\n' >"${proj}/buf.yaml"
printf 'version: v2\n' >"${proj}/buf.gen.yaml"
printf 'lockfileVersion: 9\n' >"${proj}/pnpm-lock.yaml"
printf '{}\n' >"${proj}/web/package.json"

gen_log="${work}/gen.log"
install_log="${work}/install.log"
order_log="${work}/order.log"
printf '#!/bin/sh\necho gen >>%s\necho gen >>%s\n' "${gen_log}" "${order_log}" >"${work}/fake-gen.sh"
printf '#!/bin/sh\necho install >>%s\necho install >>%s\n' "${install_log}" "${order_log}" >"${work}/fake-install.sh"
chmod +x "${work}/fake-gen.sh" "${work}/fake-install.sh"
export SHJ_GEN_CMD="${work}/fake-gen.sh"
export SHJ_INSTALL_CMD="${work}/fake-install.sh"
ensure() { "${script}" -C "${proj}" ensure; }

# 1. 没有戳文件：生成与依赖都视为过期，并且先装依赖再生成。
check "戳文件缺失时生成代码视为过期" "${script}" -C "${proj}" stale-gen
check "戳文件缺失时依赖视为过期" "${script}" -C "${proj}" stale-deps
out="$(ensure 2>&1)"
check "缺戳时重新生成一次" test "$(count "${gen_log}")" = 1
check "缺戳时安装一次" test "$(count "${install_log}")" = 1
check "依赖先于生成" test "$(head -n1 "${order_log}")" = install
check "过期时打印“生成代码已过期，自动重新生成”" grep -q '生成代码已过期，自动重新生成' <<<"${out}"
check "过期时打印依赖安装原因" grep -q '依赖已过期' <<<"${out}"

# 2. 没有改动：不再生成、不再安装。
out="$(ensure 2>&1)"
check "未改动时不重复生成" test "$(count "${gen_log}")" = 1
check "未改动时不重复安装" test "$(count "${install_log}")" = 1
check "未改动时不打印过期提示" bash -c '! grep -q 过期 <<<"$1"' _ "${out}"
check "未改动时生成代码不过期" bash -c '! "$1" -C "$2" stale-gen' _ "${script}" "${proj}"

# 3. 改动一个 proto：过期，重新生成一次，之后又稳定。
printf 'message B {}\n' >>"${proj}/proto/shj/v1/a.proto"
check "改动 proto 后检测为过期" "${script}" -C "${proj}" stale-gen
ensure >/dev/null 2>&1
check "改动 proto 后重新生成" test "$(count "${gen_log}")" = 2
check "重新生成后不再过期" bash -c '! "$1" -C "$2" stale-gen' _ "${script}" "${proj}"
ensure >/dev/null 2>&1
check "重新生成后再检查不重复生成" test "$(count "${gen_log}")" = 2
check "只改 proto 不触发安装" test "$(count "${install_log}")" = 1

# 4. 新增 proto 文件、改 buf 配置也算过期。
printf 'message C {}\n' >"${proj}/proto/shj/v1/c.proto"
check "新增 proto 文件检测为过期" "${script}" -C "${proj}" stale-gen
ensure >/dev/null 2>&1
printf 'version: v2\nlint: {}\n' >"${proj}/buf.gen.yaml"
check "改 buf 配置检测为过期" "${script}" -C "${proj}" stale-gen
ensure >/dev/null 2>&1

# 5. 戳文件被删：视为过期。
gens_before="$(count "${gen_log}")"
rm -f "${proj}/server/internal/gen/pb/.proto-stamp"
check "删掉戳文件后视为过期" "${script}" -C "${proj}" stale-gen
ensure >/dev/null 2>&1
check "删掉戳文件后重新生成" test "$(count "${gen_log}")" = "$((gens_before + 1))"

# 6. 生成目录被删：视为过期。
rm -rf "${proj}/ops/src/gen/shj"
check "生成目录缺失视为过期" "${script}" -C "${proj}" stale-gen
mkdir -p "${proj}/ops/src/gen/shj"
ensure >/dev/null 2>&1

# 7. 锁文件变了：重新安装；node_modules 缺失：重新安装。
installs_before="$(count "${install_log}")"
printf 'lockfileVersion: 9\n# changed\n' >"${proj}/pnpm-lock.yaml"
check "锁文件变了依赖视为过期" "${script}" -C "${proj}" stale-deps
ensure >/dev/null 2>&1
check "锁文件变了重新安装" test "$(count "${install_log}")" = "$((installs_before + 1))"
ensure >/dev/null 2>&1
check "重新安装后不重复安装" test "$(count "${install_log}")" = "$((installs_before + 1))"
rm -rf "${proj}/node_modules"
check "node_modules 缺失依赖视为过期" "${script}" -C "${proj}" stale-deps
ensure >/dev/null 2>&1
check "node_modules 缺失重新安装" test "$(count "${install_log}")" = "$((installs_before + 2))"

# 8. 安装或生成命令失败：整体失败，不写戳（下次仍视为过期）。
printf 'message D {}\n' >>"${proj}/proto/shj/v1/a.proto"
if SHJ_GEN_CMD="false" ensure >/dev/null 2>&1; then bad "生成失败时 ensure 应失败"; else ok "生成失败时 ensure 失败"; fi
check "生成失败后仍视为过期" "${script}" -C "${proj}" stale-gen

# 9. Makefile：check、check-quick、check-main 都经由 gen-ensure，gen-ensure 调本脚本，gen 结束写戳。
cd "${root}"
# 不用 make -n：带 $(MAKE) 的配方在 -n 下也会真的执行（ISS-225）。
for t in check check-quick check-main; do
	if grep -Eq "^${t}:[^#]* gen-ensure( |$)" Makefile; then
		ok "make ${t} 依赖 gen-ensure"
	else
		bad "make ${t} 没有依赖 gen-ensure"
	fi
done
if grep -A3 '^gen-ensure:' Makefile | grep -q 'tools/checks/ensure.sh'; then
	ok "gen-ensure 调用 ensure.sh"
else
	bad "gen-ensure 没有调用 ensure.sh"
fi
if grep -A8 '^gen:' Makefile | grep -q 'ensure.sh stamp-gen'; then
	ok "make gen 结束时写戳"
else
	bad "make gen 没有写戳"
fi

exit "${fail}"
