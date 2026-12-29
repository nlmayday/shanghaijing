#!/usr/bin/env bash
# P1-D22：make check-quick 的实现。
#   改动文件 = 相对起点（默认 origin/main 与 HEAD 的合并基）的已提交改动 + 工作区未提交改动 + 未跟踪文件
#   起点 SINCE：变基后填变基前的 origin/main 提交，用来列出新进来的提交改了哪些文件（只报告）
#   范围只按本分支自己的改动（相对合并基）由 shj-check scope 计算：Go 包及依赖它们的包、前端要不要跑、
#   是否改跑完整检查。新进来的提交不加检查量：作者已检查过，main 由 make check-main 兜底（总指挥 2026-12-15）。
#   本分支只改 web、新进来的提交动了 proto 时，前端照常全量跑 ts、size（gen-ensure 先重新生成过期的代码），不跑 Go。
# 总跑的秒级检查：gofmt、导入方向、禁用调用、公开仓库检查。
# data/ 下有改动时另跑 data-check（check-data 步骤，DEC-2026-153③）。
# Go 测试带 -short，跳过 sim 包的长仿真用例；本分支自己的改动动了 sim、rules 或战斗、掉落、经济配置时
# 不带 -short 跑完整仿真（SIM_FULL，路径见 server/cmd/shj-check/scope.go 的 simFullPaths；总指挥 2026-12-25）。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${root}"

base_ref="${BASE_REF:-origin/main}"
if ! git rev-parse --verify -q "${base_ref}" >/dev/null; then
	echo "check-quick: 找不到 ${base_ref}，先 git fetch origin"
	exit 2
fi
merge_base="$(git merge-base HEAD "${base_ref}")"
since="${SINCE:-${merge_base}}"
if ! git rev-parse --verify -q "${since}^{commit}" >/dev/null; then
	echo "check-quick: SINCE=${since} 不是有效的提交"
	exit 2
fi

log_dir="${QUICK_LOG_DIR:-${root}/reports/check-logs}"
mkdir -p "${log_dir}"
rm -f "${log_dir}"/*.log "${log_dir}/summary.tsv" "${log_dir}/changed.txt" "${log_dir}/incoming.txt"

{
	git diff --name-only --no-renames "${merge_base}"
	git ls-files --others --exclude-standard
} | sort -u >"${log_dir}/changed.txt"
: >"${log_dir}/incoming.txt"
if [ -n "${SINCE:-}" ]; then
	git diff --name-only --no-renames "${since}" "${merge_base}" >"${log_dir}/incoming.txt"
fi

norace_dirs="$(sed -n 's/^NORACE_DIRS := //p' Makefile | tr ' ' ',')"

scope="$(go -C server run ./cmd/shj-check scope -repo .. -files "${log_dir}/changed.txt" \
	-incoming "${log_dir}/incoming.txt" -norace "${norace_dirs}")"
echo "${scope}" >"${log_dir}/scope.txt"
GO_ALL="$(sed -n 's/^GO_ALL=//p' <<<"${scope}")"
GO_PKGS="$(sed -n 's/^GO_PKGS=//p' <<<"${scope}")"
GO_NORACE="$(sed -n 's/^GO_NORACE=//p' <<<"${scope}")"
WEB="$(sed -n 's/^WEB=//p' <<<"${scope}")"
FULL="$(sed -n 's/^FULL=//p' <<<"${scope}")"
DATA_CHECK="$(sed -n 's/^DATA_CHECK=//p' <<<"${scope}")"
SIM_FULL="$(sed -n 's/^SIM_FULL=//p' <<<"${scope}")"

if [ "${FULL}" = 1 ]; then
	echo "check-quick: 本分支的改动动了 proto/、platform、rules、go.mod、Makefile 或 budget 配置，改跑完整 make check"
	exec make check
fi

n_changed="$(wc -l <"${log_dir}/changed.txt" | tr -d ' ')"
n_incoming="$(wc -l <"${log_dir}/incoming.txt" | tr -d ' ')"
n_pkgs="$(wc -w <<<"${GO_PKGS}" | tr -d ' ')"
if [ "${GO_ALL}" = 1 ]; then go_desc="全部包"; else go_desc="${n_pkgs} 个包"; fi
if [ "${WEB}" = 1 ]; then web_desc="跑"; else web_desc="跳过"; fi
if [ "${DATA_CHECK}" = 1 ]; then data_desc="跑"; else data_desc="跳过"; fi
if [ "${SIM_FULL}" = 1 ]; then short_desc="完整仿真（不带 -short）"; else short_desc="-short（长仿真用例留给 check-main）"; fi
echo "check-quick: 合并基 ${merge_base:0:10}，本分支 ${n_changed} 个改动文件（新进来的提交改了 ${n_incoming} 个文件，不加检查）；Go ${go_desc}、${short_desc}，前端${web_desc}，data-check ${data_desc}"

targets=(check-quick-fast)
if [ "${GO_ALL}" = 1 ] || [ -n "${GO_PKGS}" ]; then targets+=(check-quick-go); fi
if [ "${WEB}" = 1 ]; then targets+=(check-quick-web); fi
# DEC-2026-153③：data/ 下有改动就跑 data-check。
if [ "${DATA_CHECK}" = 1 ]; then targets+=(check-data); fi
# P1-D17：Go 或 data/ 有改动就执行全部试验场用例（秒级）。
if [ "${DATA_CHECK}" = 1 ] || [ "${GO_ALL}" = 1 ] || [ -n "${GO_PKGS}" ]; then targets+=(check-cases); fi

rc=0
make -s -k -j3 "${targets[@]}" GO_ALL="${GO_ALL}" GO_PKGS="${GO_PKGS}" GO_NORACE="${GO_NORACE}" SIM_FULL="${SIM_FULL}" || rc=1
tools/checks/summary.sh "${log_dir}" || rc=1
if [ "${rc}" -ne 0 ]; then
	echo "make check-quick: 失败"
	exit 1
fi
echo "make check-quick: 通过（只覆盖改动范围；合入后由 make check-main 兜底）"
