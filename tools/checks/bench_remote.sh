#!/usr/bin/env bash
# 基准回退的跑法（ISS-170，总指挥裁定 2026-12-30）：在开发机的一次性容器里跑，结果与
# tools/bench/baseline-linux-arm64.txt 比较。开发机的 Docker 是 linux/arm64，go.mod 的工具链
# 在那边下载不了，所以不在开发机上编译：本机交叉编译（CGO 关）各包的测试二进制，用 ssh 管道拷到
# 开发机临时目录，再用一个一次性容器逐个运行（-bench . -benchmem -count 5）。
#
# 用法：bench_remote.sh <结果文件>
# 退出码：0 跑完，结果写在 <结果文件>；10 跳过（没设 SHJ_DEV_HOST、ssh 连不上、开发机不是 linux/arm64）；
#         其他 失败（编译、拷贝或容器运行出错）。跳过不挡 check-main，由 Makefile 处理。
# 访问方式与 deploy/deploy.sh 相同：SHJ_DEV_HOST + 免口令 ssh，PATH 前缀沿用 SHJ_REMOTE_PATH_PREFIX。
# 清理：无论成败，删容器、删临时目录、删本脚本拉取的镜像（开发机上已有的镜像不动），不建卷（容器靠 docker cp 拿到文件，不用绑定挂载），
# 不碰别的项目的容器与数据。跑前跑后各记一次 docker system df 与数据目录的 df 到标准错误。
# 本脚本不拿开发用的重任务锁（make check 自己已持本机检查锁）；在本机并行跑多套时由调用方加锁。
set -uo pipefail

SKIP=10
out="${1:?用法：bench_remote.sh <结果文件>}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
host="${SHJ_DEV_HOST:-}"
image="${SHJ_BENCH_IMAGE:-golang:1.25-bookworm}"
path_prefix="${SHJ_REMOTE_PATH_PREFIX:-/opt/homebrew/bin:/usr/local/bin}"
# 需要数据库的基准（BenchmarkWalletPost，P2-B02：≤2 ms，上限写在 tools/bench/caps.txt）只在传入
# SHJ_TEST_DATABASE_URL（及 SHJ_TEST_REDIS_URL，测试夹具要求两者）时带上（Makefile 的 STORE_ENV 机制给出，口令由 Makefile 读口令文件，本脚本不读文件）；
# 它在开发机的容器里与库同机跑，连库地址里的主机换成 host.docker.internal。没传就不测它，不算失败。
exclude_re='^internal/persist/'
db_url="${SHJ_TEST_DATABASE_URL:-}"
redis_url="${SHJ_TEST_REDIS_URL:-}"
if [ -n "${db_url}" ]; then
	exclude_re='^$'
	db_url="${db_url/@${host}:/@host.docker.internal:}"
	redis_url="${redis_url/@${host}:/@host.docker.internal:}"
fi

skip() { echo "基准回退：跳过（$1）" >&2; exit "${SKIP}"; }

[ -n "${host}" ] || skip "没有设置 SHJ_DEV_HOST"
[[ "${host}" =~ ^[A-Za-z0-9][A-Za-z0-9._@-]*$ ]] || { echo "bench_remote: SHJ_DEV_HOST 的值不受支持" >&2; exit 2; }
[[ "${path_prefix}" =~ ^[A-Za-z0-9._/:-]+$ ]] || { echo "bench_remote: SHJ_REMOTE_PATH_PREFIX 的值不受支持" >&2; exit 2; }
[[ "${image}" =~ ^[A-Za-z0-9._/:-]+$ ]] || { echo "bench_remote: SHJ_BENCH_IMAGE 的值不受支持" >&2; exit 2; }

SSH=(ssh -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=15 -o ServerAliveCountMax=4 --)
rsh() { "${SSH[@]}" "${host}" "export PATH='${path_prefix}':\$PATH; $1"; }

arch="$(rsh "docker version -f '{{.Server.Os}}/{{.Server.Arch}}'" 2>/dev/null </dev/null)" || skip "开发机连不上或 Docker 不可用"
[ "${arch}" = "linux/arm64" ] || skip "开发机 Docker 是 ${arch}，基线是 linux/arm64"

stage="$(mktemp -d)"
rdir=""
cname="shj-bench-$$-$(date +%s)"
pulled=0
cleanup() {
	local rc=$?
	if [ -n "${rdir}" ]; then
		rsh "docker rm -f '${cname}' >/dev/null 2>&1; rm -rf '${rdir}'; if [ '${pulled}' = 1 ]; then docker rmi '${image}' >/dev/null 2>&1; fi" </dev/null || \
			echo "bench_remote: 清理开发机失败，请手工检查容器 ${cname} 与目录 ${rdir}" >&2
		echo "--- 跑后磁盘占用" >&2
		disk_report
	fi
	rm -rf "${stage}"
	exit "${rc}"
}
disk_report() {
	# Docker 数据目录在开发机本机文件系统上才能 df；Docker Desktop 的数据在虚拟机里，改看用户目录所在盘。
	rsh "docker system df; d=\"\$(docker info -f '{{.DockerRootDir}}')\"; if [ -d \"\$d\" ]; then df -h \"\$d\"; else echo \"（Docker 数据目录不在宿主文件系统上，改看用户目录所在盘）\"; df -h \"\$HOME\"; fi" </dev/null >&2 || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

echo "--- 跑前磁盘占用" >&2
disk_report

# 带基准的包（相对 server/ 的目录）。
pkgs=()
while IFS= read -r line; do pkgs+=("${line}"); done < <(cd "${root}/server" && grep -rl --include='*_test.go' '^func Benchmark' . | xargs -n1 dirname | sed 's|^\./||' | sort -u | grep -Ev "${exclude_re}")
[ "${#pkgs[@]}" -gt 0 ] || { echo "基准回退：没有带基准的包，跳过" >&2; exit "${SKIP}"; }

echo "--- 本机交叉编译 ${#pkgs[@]} 个包的测试二进制（linux/arm64）" >&2
for p in "${pkgs[@]}"; do
	mkdir -p "${stage}/server/${p}"
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go -C "${root}/server" test -c -o "${stage}/server/${p}/bench.test" "./${p}" || { echo "bench_remote: 编译 ${p} 失败" >&2; exit 1; }
	# 有的测试按相对路径读 testdata。
	if [ -d "${root}/server/${p}/testdata" ]; then cp -R "${root}/server/${p}/testdata" "${stage}/server/${p}/testdata"; fi
done
cp -R "${root}/data" "${stage}/data"
module="$(go -C "${root}/server" list -m)"

rdir="$(rsh "mktemp -d" </dev/null)" || { echo "bench_remote: 开发机建临时目录失败" >&2; exit 1; }
[[ "${rdir}" =~ ^/[A-Za-z0-9._/-]+$ ]] || { echo "bench_remote: 开发机临时目录路径异常：${rdir}" >&2; rdir=""; exit 1; }

echo "--- 拷到开发机临时目录" >&2
tar -C "${stage}" -cf - . | "${SSH[@]}" "${host}" "tar -C '${rdir}' -xf -" || { echo "bench_remote: 拷贝失败" >&2; exit 1; }

if ! rsh "docker image inspect '${image}' >/dev/null 2>&1" </dev/null; then
	echo "--- 开发机没有 ${image}，拉取（跑完删除）" >&2
	pulled=1
	rsh "docker pull -q '${image}' >/dev/null" </dev/null || { echo "bench_remote: 拉取 ${image} 失败" >&2; exit 1; }
fi

# 一次性容器：docker create 后用 docker cp 把临时目录拷进去（不用绑定挂载：开发机是 Docker Desktop，
# 只共享部分路径；也不建卷），docker start -a 逐包顺序运行，包与包之间不并行；结束后 docker rm。
script="set -eo pipefail; for p in $(printf '%s ' "${pkgs[@]}"); do cd /w/server/\$p; echo \"pkg: ${module}/\$p\"; ./bench.test -test.run=^\$ -test.bench=. -test.benchmem -test.count=5 -test.v | grep -E \"^(Benchmark|goos:|goarch:|cpu:|--- SKIP|[[:space:]]+[A-Za-z0-9_]+[.]go:[0-9]+:)\"; done"
echo "--- 容器 ${cname} 里跑基准" >&2
create="docker create --name '${cname}' %s '${image}' bash -c '${script}' >/dev/null && docker cp '${rdir}' '${cname}:/w'"
if [ -n "${db_url}" ]; then
	# 连库地址含口令：经 ssh 标准输入写进 --env-file，不出现在命令行里；容器随后删除。
	printf 'SHJ_TEST_DATABASE_URL=%s\nSHJ_TEST_REDIS_URL=%s\n' "${db_url}" "${redis_url}" | "${SSH[@]}" "${host}" "export PATH='${path_prefix}':\$PATH; $(printf "${create}" '--env-file /dev/stdin')" || { echo "bench_remote: 建容器或拷入失败" >&2; exit 1; }
else
	rsh "$(printf "${create}" '')" </dev/null || { echo "bench_remote: 建容器或拷入失败" >&2; exit 1; }
fi
if ! rsh "docker start -a '${cname}'" </dev/null >"${out}.tmp"; then
	echo "bench_remote: 容器里运行基准失败" >&2
	rm -f "${out}.tmp"
	exit 1
fi
mv "${out}.tmp" "${out}"
echo "--- 基准结果 $(grep -c '^Benchmark' "${out}") 行，写到 ${out}" >&2
