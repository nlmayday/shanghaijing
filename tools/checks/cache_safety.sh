#!/usr/bin/env bash
# P1-D22 缓存安全检查：离线单测用 Go 测试缓存（不带 -count=1）是否安全。
# 在 mktemp 出来的独立 Go 模块里验证（不碰仓库文件，可与其他检查并行）：
#   1. 同样的输入连跑两次：第二次命中缓存
#   2. 改模块内被读取的文件 → 不命中
#   3. 改被 os.Getenv 读取的环境变量 → 不命中
#   4. 改模块外被读取的文件（相当于 data/config）：Go 自己不跟踪，仍命中——记下这个事实
#   5. 同样的改动，加上 data_stamp.sh 的 -ldflags 戳 → 不命中（Makefile 用的就是这一招）
# 另外：
#   6. data_stamp.sh 的默认路径表覆盖 data、proto；内容变了戳就变，内容不变戳不变
#   7. 扫描 server 下的测试源码：读 server/ 以外的文件，路径必须在 data_stamp.sh 的表里
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
fail=0
pass() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

# ---- 独立模块：mod/ 是模块根，ext/probe.txt 在模块根以外
mod="${tmp}/mod"
mkdir -p "${mod}/testdata" "${tmp}/ext"
printf 'module cachecheck\n\ngo 1.21\n' >"${mod}/go.mod"
printf 'one' >"${mod}/testdata/in.txt"
printf 'one' >"${tmp}/ext/probe.txt"
cat >"${mod}/probe_test.go" <<'EOF'
package cachecheck

import (
	"os"
	"testing"
)

func TestReads(t *testing.T) {
	for _, p := range []string{"testdata/in.txt", "../ext/probe.txt"} {
		if _, err := os.ReadFile(p); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Getenv("SHJ_CACHECHECK_VAR")
}
EOF

# 私有缓存目录：不受、也不影响开发者本机的缓存，且保证第一次一定是真跑。
export GOCACHE="${tmp}/gocache"
export GOFLAGS=-mod=mod

run() { (cd "${mod}" && go test "$@" ./... 2>&1 | tail -n 1); }
cached() { case "$1" in *"(cached)"*) return 0 ;; *) return 1 ;; esac }

out="$(run)"
if cached "${out}"; then bad "首次运行不应命中缓存：${out}"; else pass "首次运行真跑"; fi
out="$(run)"
if cached "${out}"; then pass "输入不变：第二次命中缓存"; else bad "输入不变却没命中缓存：${out}"; fi

# Go 不信任刚改过（2 秒内）的输入文件：每次改完等一等，免得把“不可信”误判成“跟踪了”。
settle() { sleep 2.2; }
settle
printf 'two' >"${mod}/testdata/in.txt"
settle
out="$(run)"
if cached "${out}"; then bad "改了模块内被读取的文件仍命中缓存"; else pass "改模块内被读取的文件：不命中"; fi
out="$(run)"
cached "${out}" || bad "回到稳定输入后应再次命中：${out}"

out="$(run)"
cached "${out}" || bad "回到稳定输入后应再次命中：${out}"
out="$(SHJ_CACHECHECK_VAR=a run)"
out="$(SHJ_CACHECHECK_VAR=b run)"
if cached "${out}"; then bad "改了被 os.Getenv 读取的环境变量仍命中缓存"; else pass "改被读取的环境变量：不命中"; fi

stamp_paths="${tmp}/ext"
stamp() { SHJ_STAMP_PATHS="${stamp_paths}" "${root}/tools/checks/data_stamp.sh" -C /; }
stamp_flag() { echo "-ldflags=-X cachecheck.stamp=$(stamp)"; }

run "-count=1" >/dev/null # 清掉上一轮环境变量的影响，重新建立无戳的基线
out="$(run)"
printf 'three' >"${tmp}/ext/probe.txt"
out="$(run)"
if cached "${out}"; then
	echo "note 模块外文件改动，Go 不跟踪、仍命中缓存（这就是需要数据戳的原因）"
else
	echo "note Go 现在会跟踪模块外的文件，数据戳可以去掉了"
fi

# 加戳：改文件前后戳不同，go test 不命中
out="$(run "$(stamp_flag)")"
out="$(run "$(stamp_flag)")"
cached "${out}" || bad "加戳后输入不变应命中：${out}"
settle
printf 'four' >"${tmp}/ext/probe.txt"
settle
out="$(run "$(stamp_flag)")"
if cached "${out}"; then bad "加戳后改模块外文件仍命中缓存"; else pass "加数据戳后改模块外文件：不命中"; fi

# ---- 数据戳本身
unset GOFLAGS
a="$("${root}/tools/checks/data_stamp.sh")"
b="$("${root}/tools/checks/data_stamp.sh")"
[ "${a}" = "${b}" ] && pass "数据戳稳定" || bad "同一份输入两次的戳不同"
mkdir -p "${tmp}/tree"
cp -R "${root}/data" "${root}/proto" "${root}/.env.example" "${tmp}/tree/"
mkdir -p "${tmp}/tree/web/src/net" "${tmp}/tree/web/src/i18n/locales"
cp "${root}/web/src/net/reconnect-policy.json" "${tmp}/tree/web/src/net/"
cp "${root}/web/src/i18n/locales/zh-CN.ts" "${tmp}/tree/web/src/i18n/locales/"
mkdir -p "${tmp}/tree/tools/range"
cp "${root}/tools/range/supervise.sh" "${tmp}/tree/tools/range/"
base="$("${root}/tools/checks/data_stamp.sh" -C "${tmp}/tree")"
[ "${base}" = "${a}" ] && pass "拷贝出的树与仓库的戳一致" || bad "拷贝出的树戳不同，路径表漏了文件"
for f in data/config/skill/skills.yaml proto/shj/v1/world_combat.proto web/src/net/reconnect-policy.json; do
	cp "${tmp}/tree/${f}" "${tmp}/orig"
	printf '\n# touched\n' >>"${tmp}/tree/${f}"
	changed="$("${root}/tools/checks/data_stamp.sh" -C "${tmp}/tree")"
	[ "${changed}" != "${base}" ] && pass "改 ${f}：戳变化" || bad "改 ${f} 后戳没变"
	cp "${tmp}/orig" "${tmp}/tree/${f}"
done

# ---- 扫描测试源码：读 server/ 以外的文件，顶层目录必须被戳覆盖
default_paths="$(sed -n 's/^default_paths="\(.*\)"$/\1/p' "${root}/tools/checks/data_stamp.sh")"
# 两种写法：filepath.Join("..", "..", "..", "data", ...) 与字符串 "../../../../proto/..."。
# 取连续 3 个以上 ".." 之后的第一个名字。
names="$(
	{
		grep -rhoE --include='*_test.go' '"\.\.", "\.\.", "\.\.", ("\.\.", )*"[^"]+"' "${root}/server" |
			sed -E 's/^("\.\.", )+"([^"]+)"$/\2/'
		grep -rhoE --include='*_test.go' '"(\.\./){3,}[^"/]+' "${root}/server" | sed -E 's|^"(\.\./)+||'
	} | sort -u
)"
unstamped=""
for name in ${names}; do
	case "${name}" in internal | cmd | ..) continue ;; esac
	# 仓库根下没有这个目录：是 server/ 模块里的路径（例如 world/combat/api 读 ../../../content 即
	# server/internal/content），Go 测试缓存自己会跟踪，不需要数据戳
	[ -e "${root}/${name}" ] || continue
	covered=0
	for p in ${default_paths}; do
		case "${p}" in "${name}" | "${name}"/*) covered=1 ;; esac
	done
	[ "${covered}" = 1 ] || unstamped="${unstamped} ${name}"
done
if [ -z "${unstamped}" ]; then
	pass "测试读取的 server/ 以外的路径（${names//$'\n'/ }）都被数据戳覆盖"
else
	bad "测试读取了数据戳没覆盖的路径：${unstamped}（加到 tools/checks/data_stamp.sh）"
fi

exit "${fail}"
