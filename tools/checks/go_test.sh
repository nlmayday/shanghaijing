#!/usr/bin/env bash
# 检查里的 go test 入口：把运行很久的包（SLOW_GO_PKGS，默认 server/internal/sim 与 server/internal/world）
# 单独起一次 go test，只给它们放宽包超时（SLOW_GO_TIMEOUT，默认 20m）；其余包照旧用 go test 默认的 10 分钟。
# 两次调用同时跑（与原来一次 go test 里各包并行相当）。总指挥 2026-12-27：world 带 -race 单跑约 1000 s，
# sim 约 480 s，开发机负载高时在完整检查里撞 10 分钟超时。
#
# 用法：go_test.sh <go test 参数...> -- <包...>     （包写法相对 server/，例如 ./... 或 ./internal/world）
# 参数里有 -coverprofile=<文件> 时，慢包写到 <文件>.slow，跑完合并进 <文件>。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
go_dir="${root}/server"
slow_spec="${SLOW_GO_PKGS:-./internal/sim ./internal/world}"
slow_timeout="${SLOW_GO_TIMEOUT:-20m}"

flags=()
while [ $# -gt 0 ] && [ "$1" != "--" ]; do flags+=("$1"); shift; done
if [ "${1:-}" != "--" ]; then echo "go_test.sh: 缺 -- 分隔的包列表" >&2; exit 2; fi
shift
if [ $# -eq 0 ]; then echo "go_test.sh: 包列表为空" >&2; exit 2; fi

all="$(go -C "${go_dir}" list "$@")" || { echo "go_test.sh: go list $* 失败" >&2; exit 2; }
# shellcheck disable=SC2086
slow_all="$(go -C "${go_dir}" list ${slow_spec})" || { echo "go_test.sh: go list ${slow_spec} 失败" >&2; exit 2; }

rest=(); slow=()
while IFS= read -r p; do
	[ -z "${p}" ] && continue
	if grep -qxF -- "${p}" <<<"${slow_all}"; then slow+=("${p}"); else rest+=("${p}"); fi
done <<<"${all}"

cover=""; slow_flags=()
for f in "${flags[@]+"${flags[@]}"}"; do
	case "${f}" in
	-coverprofile=*) cover="${f#-coverprofile=}"; slow_flags+=("-coverprofile=${cover}.slow") ;;
	*) slow_flags+=("${f}") ;;
	esac
done

rc=0; pid_rest=""; pid_slow=""
if [ ${#rest[@]} -gt 0 ]; then
	echo "go_test.sh: go test ${flags[*]+"${flags[*]}"} <${#rest[@]} 个包，默认超时>"
	go -C "${go_dir}" test "${flags[@]+"${flags[@]}"}" "${rest[@]}" &
	pid_rest=$!
fi
if [ ${#slow[@]} -gt 0 ]; then
	echo "go_test.sh: go test ${slow_flags[*]+"${slow_flags[*]}"} -timeout ${slow_timeout} ${slow[*]}"
	go -C "${go_dir}" test "${slow_flags[@]+"${slow_flags[@]}"}" -timeout "${slow_timeout}" "${slow[@]}" &
	pid_slow=$!
fi
if [ -n "${pid_rest}" ]; then wait "${pid_rest}" || rc=1; fi
if [ -n "${pid_slow}" ]; then wait "${pid_slow}" || rc=1; fi

if [ -n "${cover}" ] && [ ${#slow[@]} -gt 0 ]; then
	(
		cd "${go_dir}" || exit 1
		if [ ! -f "${cover}.slow" ]; then exit 0; fi
		if [ ${#rest[@]} -gt 0 ] && [ -f "${cover}" ]; then
			tail -n +2 "${cover}.slow" >>"${cover}" && rm -f "${cover}.slow"
		else
			mv "${cover}.slow" "${cover}"
		fi
	) || rc=1
fi
exit ${rc}
