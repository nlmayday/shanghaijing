#!/usr/bin/env bash
# 开发机部署（P0-D02）。在本机构建，把产物同步到 SHJ_DEV_HOST 上的 Docker 主机再启动；本机不跑容器。
#
#   deploy.sh [--dry-run] [up]   构建、同步、启动（默认）
#   deploy.sh status|logs|down   查看状态、跟踪日志、停栈
#
# 环境变量：SHJ_DEV_HOST（必填）；SHJ_REMOTE_DIR（默认 work/shanghaijing）；
# SHJ_STACK（第几套并行栈，默认 0，每套端口整体偏移 100，见 deploy/PORTS.md）；
# SHJ_DEPLOY_GOARCH（开发机架构，默认 arm64）。
# 口令在本机生成一次，存在不进仓库的 deploy/.db-password、deploy/.redis-password，
# 经 ssh 标准输入写进开发机上的 .env，不出现在命令行和临时文件里。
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

# 端口：deploy/PORTS.md 的 P0 行。服务键与 PORTS.md 的 <!-- 键 --> 一一对应。
offset=$((stack * 100))
port_keys=(workbench-api ops-web player-web postgres redis)
# macOS 自带 bash 3.2，没有关联数组，用 case。
port() {
  local base
  case "$1" in
    workbench-api) base=18000 ;;
    ops-web) base=18010 ;;
    player-web) base=18020 ;;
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

if ((dry_run)); then
  echo "host ${host}"
  echo "remote_dir ${remote_dir}"
  echo "project ${project}"
  echo "action ${action}"
  for k in "${port_keys[@]}"; do echo "port $(port "${k}") ${k}"; done
  exit 0
fi

case "${action}" in
  status)
    "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose ps"
    exit 0 ;;
  logs)
    exec ssh -t -- "${host}" "${remote_env} && docker compose logs -f --tail 100" ;;
  down)
    "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose --profile workbench down"
    exit 0 ;;
esac

echo "[deploy] 检查能否免口令登录 ${host}"
if ! "${SSH[@]}" -n -- "${host}" true; then
  echo "[deploy] ssh 到开发机失败（需要免口令的密钥登录）。没有部署任何东西。" >&2
  exit 1
fi

rm -rf "${bundle}"
mkdir -p "${bundle}/bin" "${bundle}/site/web" "${bundle}/site/ops"

profiles=""
if [[ -d "${root}/server/cmd/shj-workbench" ]]; then
  echo "[deploy] 构建 shj-workbench（linux/${goarch}）"
  (cd "${root}" && make -s gen-ensure)
  (cd "${root}/server" && CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" \
    go build -trimpath -ldflags="-s -w" -o "${bundle}/bin/shj-workbench" ./cmd/shj-workbench)
  # 任务内容录入配置前，奖励总账的任务子账读 B 线期望文件（与 shj-sim ledger 同一份，P0-D15）。
  cp "${root}/server/internal/rules/econ/testdata/quest_occupancy.txt" "${bundle}/bin/quest_occupancy.txt"
  profiles="--profile workbench"
fi

if grep -q '"build:devhost"' "${root}/web/package.json"; then
  echo "[deploy] 构建 web（带样张页）"
  (cd "${root}/web" && pnpm -s run build:devhost >/dev/null)
  cp -R "${root}/web/dist/." "${bundle}/site/web/"
fi
if grep -q '"build"' "${root}/ops/package.json"; then
  echo "[deploy] 构建 ops"
  (cd "${root}/ops" && pnpm -s run build >/dev/null)
  cp -R "${root}/ops/dist/." "${bundle}/site/ops/"
fi

echo "[deploy] 同步到 ${host}:${remote_dir}"
"${SSH[@]}" -n -- "${host}" "mkdir -p '${remote_dir}'"
rsync -az --delete -- "${bundle}/bin/" "${host}:${remote_dir}/bin/"
rsync -az --delete -- "${bundle}/site/" "${host}:${remote_dir}/site/"
rsync -az --delete --delete-excluded --exclude '.*' -- "${root}/data/" "${host}:${remote_dir}/data/"
rsync -az -- "${root}/deploy/compose.yaml" "${root}/deploy/nginx.conf" "${root}/deploy/workbench.Dockerfile" "${host}:${remote_dir}/"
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
managed='COMPOSE_PROJECT_NAME|SHJ_DB_PASSWORD|SHJ_REDIS_PASSWORD|SHJ_DB_PORT|SHJ_REDIS_PORT|SHJ_WORKBENCH_PORT|SHJ_OPS_WEB_PORT|SHJ_PLAYER_WEB_PORT'
{
  printf 'COMPOSE_PROJECT_NAME=%s\n' "${project}"
  printf 'SHJ_DB_PASSWORD=%s\n' "$(secret .db-password)"
  printf 'SHJ_REDIS_PASSWORD=%s\n' "$(secret .redis-password)"
  printf 'SHJ_DB_PORT=%s\nSHJ_REDIS_PORT=%s\n' "$(port postgres)" "$(port redis)"
  printf 'SHJ_WORKBENCH_PORT=%s\nSHJ_OPS_WEB_PORT=%s\nSHJ_PLAYER_WEB_PORT=%s\n' "$(port workbench-api)" "$(port ops-web)" "$(port player-web)"
} | "${SSH[@]}" -- "${host}" "umask 077 && cd '${remote_dir}' && touch .env && { grep -v -E '^(${managed})=' .env || true; cat; } > .env.next && mv .env.next .env"

echo "[deploy] 启动容器"
"${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose ${profiles} up -d --build --remove-orphans 2>&1 | tail -15"

echo "[deploy] 等待服务就绪"
for _ in $(seq 1 30); do
  if "${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose exec -T postgres pg_isready -U shj -d shj >/dev/null && docker compose exec -T redis redis-cli ping | grep -q PONG" 2>/dev/null &&
     curl -fsS -m 3 -o /dev/null "http://${host}:$(port player-web)/"; then
    echo "[deploy] 就绪：样张页 http://${host}:$(port player-web)/  工作台 http://${host}:$(port ops-web)/"
    echo "[deploy] PostgreSQL ${host}:$(port postgres)  Redis ${host}:$(port redis)"
    exit 0
  fi
  sleep 1
done
echo "[deploy] 服务没有就绪，用 make logs 查看" >&2
exit 1
