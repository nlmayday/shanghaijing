#!/usr/bin/env bash
# P1-D15：make range 的本体。在本机起三样东西，不需要开发机、数据库和 Redis：
#   1. 游戏服的试验场构建（-tags shjrange，内存存储），只听 127.0.0.1；
#   2. web 开发服务（127.0.0.1:5173，RANGE_WEB_PORT 可改；接口指向本机游戏服；VITE_SHJ_RANGE=1 供客户端只在本模式显示试验场入口）；
#   3. ops 开发服务（127.0.0.1:5174，RANGE_OPS_PORT 可改；试验场页在 #/range，P1-D16）。
# 游戏服跑在循环里：make range-restart 让它退出，这里重新编译并再起（改了行为模块后用）。
# Ctrl-C 结束全部。数据库与 Redis 的连接串一律从环境里去掉，试验场构建本身也不读它们。
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
cd "${root}"
run_dir="var/range"
bin="server/bin/shj-range"
game_addr="${SHJ_GAME_ADDR:-127.0.0.1:18030}"
gm_addr="${SHJ_GM_ADDR:-127.0.0.1:18040}"
web_port="${RANGE_WEB_PORT:-5173}"
ops_port="${RANGE_OPS_PORT:-5174}"
origins="http://127.0.0.1:${web_port},http://localhost:${web_port},http://127.0.0.1:${ops_port},http://localhost:${ops_port}"
mkdir -p "${run_dir}"
rm -f "${run_dir}/stop"

# GM 口令（ops 页面用）只生成在本机运行目录，不进 git、不打印。
umask 077
[ -s "${run_dir}/gm-key" ] || openssl rand -hex 24 >"${run_dir}/gm-key"
umask 022

pids=()
cleanup() {
	touch "${run_dir}/stop"
	[ -s "${run_dir}/server.pid" ] && kill -TERM "$(cat "${run_dir}/server.pid")" 2>/dev/null || true
	for p in "${pids[@]}"; do kill -TERM "${p}" 2>/dev/null || true; done
	wait 2>/dev/null || true
	rm -f "${run_dir}/server.pid"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

[ -f dist/maps/test_range/map.bake.json ] || make -s maps  # 默认试验场场地（P1-D15 后续）缺了也重烘
[ -d web/public/packs ] || echo "提示：web/public/packs 不存在，画面会缺素材；先 make assets（首次需要下载素材）" >&2
echo "提示：素材包太旧时角色会画成占位图，脚本查不出旧包；先跑 make assets，更新素材包后要重起 make range（vite 只在启动时读 public/）" >&2
for ws in web ops; do
	[ -d "${ws}/node_modules" ] || pnpm -C "${ws}" install --frozen-lockfile
done

VITE_SHJ_RANGE=1 VITE_SHJ_API_BASE="http://${game_addr}" pnpm -C web exec vite --host 127.0.0.1 --port "${web_port}" --strictPort &
pids+=($!)
# 试验场页（P1-D16）：/range/ 经 ops 开发服务同源转给游戏服；左侧嵌入的玩家网页地址。
SHJ_RANGE_GAME="http://${game_addr}" VITE_SHJ_RANGE=1 VITE_SHJ_RANGE_WEB="http://127.0.0.1:${web_port}" \
	pnpm -C ops exec vite --host 127.0.0.1 --port "${ops_port}" --strictPort &
pids+=($!)

build() {
	echo "range: 编译游戏服（-tags shjrange）"
	go -C server build -tags shjrange -ldflags "-X github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo.commit=$(git rev-parse --short=12 HEAD 2>/dev/null || echo range)" -o bin/shj-range ./cmd/shj-gameserver
}

while [ ! -e "${run_dir}/stop" ]; do
	if ! build; then
		echo "range: 编译失败，改好后 make range-restart（或 Ctrl-C 退出）" >&2
		sleep 86400 &
		echo $! >"${run_dir}/server.pid"
		wait "$(cat "${run_dir}/server.pid")" || true
		continue
	fi
	env -u SHJ_DATABASE_URL -u SHJ_REDIS_URL -u SHJ_ENV \
		SHJ_GAME_ADDR="${game_addr}" SHJ_GM_ADDR="${gm_addr}" SHJ_GM_KEY="$(cat "${run_dir}/gm-key")" SHJ_ALLOWED_ORIGINS="${origins}" \
		SHJ_CONFIG_DIR="${root}/data/config" SHJ_TELEMETRY_DIR="${run_dir}/telemetry" \
		"${bin}" range &
	echo $! >"${run_dir}/server.pid"
	echo "range: 游戏服启动中（日志里出现 range.ready 即可用），web http://127.0.0.1:${web_port} ，ops http://127.0.0.1:${ops_port}"
	wait "$(cat "${run_dir}/server.pid")" || true
done
