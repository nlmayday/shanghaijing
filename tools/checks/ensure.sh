#!/usr/bin/env bash
# 检查前自动检测生成代码与依赖是否过期（总指挥要求）。
#
# 过去 gen-ensure 只看生成目录在不在，目录存在但 proto 已变时不会重新生成；
# node_modules 同理。本脚本比内容：
#   生成代码：proto/**/*.proto 与 buf.yaml、buf.gen.yaml（有 buf.lock 则一并）取哈希，
#             和戳文件 server/internal/gen/pb/.proto-stamp 比；不同、戳缺失、生成目录缺失都算过期，
#             过期就跑 make gen（gen 结束时写戳）。
#   依赖：    pnpm-lock.yaml 的哈希和 node_modules/.shj-lock-stamp 比；不同、戳缺失、node_modules 缺失
#             都算过期，过期就 pnpm install --frozen-lockfile（成功后写戳）。
# 依赖先于生成（make gen 要用 node_modules 里的 protoc-gen-es）。
# 戳文件在被 .gitignore 忽略的目录里，不进 git；本脚本不改生成物本身。
#
# 用法：ensure.sh [-C 根目录] [ensure|stale-gen|stale-deps|stamp-gen|stamp-deps]
#   ensure（默认）：按需安装依赖、重新生成
#   stale-gen / stale-deps：过期则退出 0，不过期退出 1，不做任何改动
#   stamp-gen / stamp-deps：按当前内容写戳
# 环境变量 SHJ_GEN_CMD、SHJ_INSTALL_CMD 可替换要执行的命令（脚本测试用）。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
if [ "${1:-}" = "-C" ]; then
	root="$(cd "$2" && pwd)"
	shift 2
fi
cmd="${1:-ensure}"
cd "${root}"

gen_stamp_file="server/internal/gen/pb/.proto-stamp"
deps_stamp_file="node_modules/.shj-lock-stamp"

hash_files() {
	LC_ALL=C sort -z | xargs -0 shasum -a 256 | shasum -a 256 | cut -c1-16
}

gen_hash() {
	{
		find proto -type f -name '*.proto' -print0 2>/dev/null || true
		for f in buf.yaml buf.gen.yaml buf.lock; do
			if [ -f "${f}" ]; then printf '%s\0' "${f}"; fi
		done
	} | hash_files
}

deps_hash() {
	if [ -f pnpm-lock.yaml ]; then
		shasum -a 256 pnpm-lock.yaml | cut -c1-16
	else
		echo none
	fi
}

# 生成目录缺失的判断沿用原 gen-ensure：web 声明了运行时依赖才要求 web/src/gen/shj。
gen_dirs_missing() {
	[ ! -d server/internal/gen/pb ] && return 0
	[ ! -d ops/src/gen/shj ] && return 0
	if [ -f web/package.json ] && grep -q '"@bufbuild/protobuf"' web/package.json && [ ! -d web/src/gen/shj ]; then
		return 0
	fi
	return 1
}

stale_gen_reason() {
	if gen_dirs_missing; then
		echo "生成目录缺失"
	elif [ ! -f "${gen_stamp_file}" ]; then
		echo "没有戳文件（${gen_stamp_file}）"
	elif [ "$(cat "${gen_stamp_file}")" != "$(gen_hash)" ]; then
		echo "proto 或 buf 配置与上次生成时不同"
	else
		return 1
	fi
}

stale_deps_reason() {
	if [ ! -d node_modules ]; then
		echo "node_modules 缺失"
	elif [ ! -f "${deps_stamp_file}" ]; then
		echo "node_modules 里没有锁文件戳"
	elif [ "$(cat "${deps_stamp_file}")" != "$(deps_hash)" ]; then
		echo "pnpm-lock.yaml 与已安装依赖不一致"
	else
		return 1
	fi
}

stamp_gen() {
	mkdir -p "$(dirname "${gen_stamp_file}")"
	gen_hash >"${gen_stamp_file}"
}

stamp_deps() {
	mkdir -p node_modules
	deps_hash >"${deps_stamp_file}"
}

case "${cmd}" in
stale-gen) stale_gen_reason >/dev/null ;;
stale-deps) stale_deps_reason >/dev/null ;;
stamp-gen) stamp_gen ;;
stamp-deps) stamp_deps ;;
ensure)
	if reason="$(stale_deps_reason)"; then
		echo "依赖已过期（${reason}），自动 pnpm install --frozen-lockfile"
		${SHJ_INSTALL_CMD:-pnpm install --frozen-lockfile}
		stamp_deps
	fi
	if reason="$(stale_gen_reason)"; then
		echo "生成代码已过期，自动重新生成（${reason}）"
		${SHJ_GEN_CMD:-make -s gen}
		stamp_gen
	fi
	;;
*)
	echo "用法：ensure.sh [-C 根目录] [ensure|stale-gen|stale-deps|stamp-gen|stamp-deps]" >&2
	exit 2
	;;
esac
