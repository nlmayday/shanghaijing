#!/usr/bin/env bash
# 开发机部署（P0-D02、P1-D12）。在本机构建，把产物同步到 SHJ_DEV_HOST 上的 Docker 主机再启动；本机不跑容器。
#
#   deploy.sh [--dry-run] [up]   构建、同步、起存储、迁移、切换版本、冒烟（默认）
#   deploy.sh status|logs|down   查看状态、跟踪日志、停栈
#
# 环境变量：SHJ_DEV_HOST（必填）；SHJ_REMOTE_DIR（默认 work/shanghaijing）；
# SHJ_STACK（第几套并行栈，默认 0，每套端口整体偏移 100，见 deploy/PORTS.md）；
# SHJ_DEPLOY_GOARCH（开发机架构，默认 arm64）；SHJ_DEPLOY_EXTRA_ORIGINS（玩家站点的其他 Origin，逗号分隔，
# 例如开发机的主机名或 https 入口）。
# 口令与密钥在本机生成一次，存在不进仓库的 deploy/.db-password、.redis-password、.gm-key、
# .telemetry-anon-key，经 ssh 标准输入写进开发机上的 .env，不出现在命令行、镜像和临时文件里。
set -euo pipefail

dry_run=0
action=up
for arg in "$@"; do
  case "${arg}" in
    --dry-run) dry_run=1 ;;
    up|status|logs|down) action="${arg}" ;;
    *) echo "[deploy] 未知参数：${arg}" >&2; exit 2 ;;
  esac
done

host="${SHJ_DEV_HOST:-}"
remote_dir="${SHJ_REMOTE_DIR:-work/shanghaijing}"
stack="${SHJ_STACK:-0}"
goarch="${SHJ_DEPLOY_GOARCH:-arm64}"
remote_path_prefix="${SHJ_REMOTE_PATH_PREFIX:-/opt/homebrew/bin:/usr/local/bin}"
extra_origins="${SHJ_DEPLOY_EXTRA_ORIGINS:-}"

if [[ -z "${host}" ]]; then
  echo "[deploy] 没有设置 SHJ_DEV_HOST（开发机地址，写在 .env）" >&2
  exit 2
fi
# 这些值会进远端 shell 命令，只接受普通的主机名与路径字符。
require_plain() {
  if [[ ! "$2" =~ $3 ]]; then echo "[deploy] $1 的值不受支持：$2" >&2; exit 2; fi
}
require_plain SHJ_DEV_HOST "${host}" '^[A-Za-z0-9][A-Za-z0-9._@-]*$'
require_plain SHJ_REMOTE_DIR "${remote_dir}" '^[A-Za-z0-9._][A-Za-z0-9._/-]*$'
require_plain SHJ_STACK "${stack}" '^[0-9]$'
require_plain SHJ_DEPLOY_GOARCH "${goarch}" '^(arm64|amd64)$'
require_plain SHJ_REMOTE_PATH_PREFIX "${remote_path_prefix}" '^[A-Za-z0-9._/:-]+$'
if [[ -n "${extra_origins}" ]]; then
  require_plain SHJ_DEPLOY_EXTRA_ORIGINS "${extra_origins}" '^[A-Za-z0-9.:/,_-]+$'
fi

# 端口：deploy/PORTS.md 的 P0、P1 行。服务键与 PORTS.md 的 <!-- 键 --> 一一对应。
offset=$((stack * 100))
port_keys=(workbench-api ops-web player-web gameserver gm-api postgres redis)
# macOS 自带 bash 3.2，没有关联数组，用 case。
port() {
  local base
  case "$1" in
    workbench-api) base=18000 ;;
    ops-web) base=18010 ;;
    player-web) base=18020 ;;
    gameserver) base=18030 ;;
    gm-api) base=18040 ;;
    postgres) base=18432 ;;
    redis) base=18379 ;;
    *) echo "[deploy] 未知服务键：$1" >&2; exit 2 ;;
  esac
  echo $((base + offset))
}

project="shanghaijing"
if ((stack > 0)); then
  project="shanghaijing-${stack}"
  remote_dir="${remote_dir}-${stack}"
fi

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bundle="${root}/deploy/.bundle"
SSH=(ssh -o BatchMode=yes -o ConnectTimeout=10 -o ServerAliveInterval=15 -o ServerAliveCountMax=4)
remote_env="export PATH='${remote_path_prefix}':\$PATH; cd '${remote_dir}'"
# 部署步骤，按执行顺序（deploy_test.sh 核对：迁移先于切换版本）。
steps=(build sync stores migrate up smoke)

if ((dry_run)); then
  echo "host ${host}"
  echo "remote_dir ${remote_dir}"
  echo "project ${project}"
  echo "action ${action}"
  for k in "${port_keys[@]}"; do echo "port $(port "${k}") ${k}"; done
  for s in "${steps[@]}"; do echo "step ${s}"; done
  exit 0
fi

profiles="--profile workbench"
case "${action}" in
  status)
    "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose ps"
    exit 0 ;;
  logs)
    exec ssh -t -- "${host}" "${remote_env} && docker compose logs -f --tail 100" ;;
  down)
    "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose ${profiles} down"
    exit 0 ;;
esac

echo "[deploy] 检查能否免口令登录 ${host}"
if ! "${SSH[@]}" -n -- "${host}" true; then
  echo "[deploy] ssh 到开发机失败（需要免口令的密钥登录）。没有部署任何东西。" >&2
  exit 1
fi

# ---- step build
rm -rf "${bundle}"
mkdir -p "${bundle}/bin" "${bundle}/site/web" "${bundle}/site/ops"
(cd "${root}" && make -s gen-ensure)
commit="$(git -C "${root}" rev-parse --short=12 HEAD)"
built_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
config_hash="$(cd "${root}/server" && go run ./cmd/shj-cfg hash -config "${root}/data/config" -schema "${root}/data/schema" 2>/dev/null | sed -n 's/^config_hash //p')"
config_hash="${config_hash:-unknown}"
buildinfo="github.com/nlmayday/shanghaijing/server/cmd/internal/buildinfo"
ldflags="-s -w -X ${buildinfo}.commit=${commit} -X ${buildinfo}.builtAt=${built_at} -X ${buildinfo}.configHash=${config_hash}"
for prog in shj-workbench shj-gameserver; do
  echo "[deploy] 构建 ${prog}（linux/${goarch}，${commit}）"
  (cd "${root}/server" && CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" \
    go build -trimpath -ldflags="${ldflags}" -o "${bundle}/bin/${prog}" "./cmd/${prog}")
done
# 任务内容录入配置前，奖励总账的任务子账读 B 线期望文件（与 shj-sim ledger 同一份，P0-D15）。
cp "${root}/server/internal/rules/econ/testdata/quest_occupancy.txt" "${bundle}/bin/quest_occupancy.txt"

# 客户端世界页运行时读 dist/maps 的烘焙产物（P1-C08 他方请求）：先烘焙再构建。
echo "[deploy] 烘焙地图（make maps）"
(cd "${root}" && make -s maps >/dev/null)
# 资源清单与素材包（web/public/packs，不进 git）：客户端启动先读清单，缺了进不了登录页。
echo "[deploy] 生成素材包与资源清单（make assets）"
(cd "${root}" && make -s assets >/dev/null)
echo "[deploy] 构建 web（带样张页）"
(cd "${root}/web" && pnpm -s run build:devhost >/dev/null)
cp -R "${root}/web/dist/." "${bundle}/site/web/"
echo "[deploy] 构建 ops"
(cd "${root}/ops" && pnpm -s run build >/dev/null)
cp -R "${root}/ops/dist/." "${bundle}/site/ops/"

# ---- step sync
echo "[deploy] 同步到 ${host}:${remote_dir}"
"${SSH[@]}" -n -- "${host}" "mkdir -p '${remote_dir}'"
rsync -az --delete -- "${bundle}/bin/" "${host}:${remote_dir}/bin/"
rsync -az --delete -- "${bundle}/site/" "${host}:${remote_dir}/site/"
rsync -az --delete --delete-excluded --exclude '.*' -- "${root}/data/" "${host}:${remote_dir}/data/"
rsync -az -- "${root}/deploy/compose.yaml" "${root}/deploy/nginx.conf" "${root}/deploy/workbench.Dockerfile" \
  "${root}/deploy/gameserver.Dockerfile" "${root}/deploy/gameserver-entry.sh" "${host}:${remote_dir}/"
rsync -az -- "${root}/deploy/dockerignore" "${host}:${remote_dir}/.dockerignore"

# 口令文件只有一份：主检出目录的 deploy/ 下，各 worktree 共用。开发机上的数据库卷用第一次的口令
# 初始化，换一份口令就连不上了，所以绝不能每个 worktree 各生成一份。
main_wt="$(git -C "${root}" worktree list --porcelain | sed -n '1s/^worktree //p')"
secrets_dir="${main_wt:-${root}}/deploy"
secret() {
  local file="${secrets_dir}/$1"
  if [[ ! -s "${file}" && -s "${root}/deploy/$1" ]]; then
    (umask 077 && cp "${root}/deploy/$1" "${file}")
  fi
  if [[ ! -s "${file}" ]]; then
    (umask 077 && openssl rand -hex 24 > "${file}")
    echo "[deploy] 生成 deploy/$1" >&2
  fi
  tr -d '[:space:]' < "${file}"
}
origins="http://${host##*@}:$(port player-web)"
if [[ -n "${extra_origins}" ]]; then origins="${origins},${extra_origins}"; fi
managed='COMPOSE_PROJECT_NAME|SHJ_DB_PASSWORD|SHJ_REDIS_PASSWORD|SHJ_GM_KEY|SHJ_TELEMETRY_ANON_KEY|SHJ_ALLOWED_ORIGINS|SHJ_DB_PORT|SHJ_REDIS_PORT|SHJ_WORKBENCH_PORT|SHJ_OPS_WEB_PORT|SHJ_PLAYER_WEB_PORT|SHJ_GAMESERVER_PORT|SHJ_GM_PORT'
{
  printf 'COMPOSE_PROJECT_NAME=%s\n' "${project}"
  printf 'SHJ_DB_PASSWORD=%s\n' "$(secret .db-password)"
  printf 'SHJ_REDIS_PASSWORD=%s\n' "$(secret .redis-password)"
  printf 'SHJ_GM_KEY=%s\n' "$(secret .gm-key)"
  printf 'SHJ_TELEMETRY_ANON_KEY=%s\n' "$(secret .telemetry-anon-key)"
  printf 'SHJ_ALLOWED_ORIGINS=%s\n' "${origins}"
  printf 'SHJ_DB_PORT=%s\nSHJ_REDIS_PORT=%s\n' "$(port postgres)" "$(port redis)"
  printf 'SHJ_WORKBENCH_PORT=%s\nSHJ_OPS_WEB_PORT=%s\nSHJ_PLAYER_WEB_PORT=%s\n' "$(port workbench-api)" "$(port ops-web)" "$(port player-web)"
  printf 'SHJ_GAMESERVER_PORT=%s\nSHJ_GM_PORT=%s\n' "$(port gameserver)" "$(port gm-api)"
} | "${SSH[@]}" -- "${host}" "umask 077 && cd '${remote_dir}' && touch .env && { grep -v -E '^(${managed})=' .env || true; cat; } > .env.next && mv .env.next .env"

# ---- step stores
echo "[deploy] 启动 PostgreSQL 与 Redis"
"${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose up -d postgres redis 2>&1 | tail -5"
stores_ready=0
for _ in $(seq 1 60); do
  if "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose exec -T postgres pg_isready -U shj -d shj >/dev/null && docker compose exec -T redis redis-cli ping | grep -q PONG" 2>/dev/null; then
    stores_ready=1
    break
  fi
  sleep 1
done
if ((!stores_ready)); then
  echo "[deploy] PostgreSQL 或 Redis 没有就绪，未切换版本；用 make logs 查看" >&2
  exit 1
fi

# ---- step migrate：用新镜像执行迁移；失败时不切换版本（正在运行的旧容器不动）。
echo "[deploy] 构建游戏服镜像并执行迁移"
"${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose build gameserver 2>&1 | tail -3"
if ! "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose run --rm --no-deps gameserver migrate"; then
  echo "[deploy] 迁移失败，未切换版本（旧版本照常运行）；用 make logs 查看" >&2
  exit 1
fi

# ---- step up
echo "[deploy] 切换版本"
"${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose ${profiles} up -d --build --remove-orphans 2>&1 | tail -15"
# nginx.conf 是单文件挂载：rsync 换了文件，运行中的容器仍看旧文件，重启 web 让新配置生效。
"${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose restart web 2>&1 | tail -2"

# ---- step smoke
echo "[deploy] 等待游戏服就绪"
for _ in $(seq 1 60); do
  if curl -fsS -m 3 -o /dev/null "http://${host##*@}:$(port player-web)/healthz"; then
    break
  fi
  sleep 1
done
echo "[deploy] 冒烟"
if ! SHJ_DEV_HOST="${host}" SHJ_STACK="${stack}" "${root}/deploy/smoke.sh"; then
  echo "[deploy] 冒烟没有通过，用 make logs 查看" >&2
  exit 1
fi
echo "[deploy] 就绪：玩家网页 http://${host##*@}:$(port player-web)/  工作台与 GM 页面 http://${host##*@}:$(port ops-web)/"
echo "[deploy] PostgreSQL ${host##*@}:$(port postgres)  Redis ${host##*@}:$(port redis)"
