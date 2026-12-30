#!/usr/bin/env bash
# 开发机部署（P0-D02、P1-D12）。在本机构建，把产物同步到 SHJ_DEV_HOST 上的 Docker 主机再启动；本机不跑容器。
#
#   deploy.sh [--dry-run] [up]   构建、同步、起存储、迁移、切换版本、冒烟（默认）
#   deploy.sh status|logs|down   查看状态、跟踪日志、停栈
#
# 环境变量：SHJ_DEV_HOST（必填）；SHJ_REMOTE_DIR（默认 work/shanghaijing）；
# SHJ_STACK（第几套并行栈，默认 0，每套端口整体偏移 100，见 deploy/PORTS.md）；
# SHJ_DEPLOY_GOARCH（开发机架构，默认 arm64）；SHJ_DEPLOY_EXTRA_ORIGINS（玩家站点的其他 Origin，逗号分隔，
# 例如开发机的主机名或 https 入口）；资源包上传对象存储的 SHJ_PACKS_*（可选，见 deploy/publish_packs.sh）。
# 部署参数文件 deploy/deploy.conf（进 git）：SHJ_MIGRATE_WAIT_S（迁移等待上限，秒），同名环境变量优先。
# TLS（DEC-2026-138）：内网 CA 与服务器证书在开发机上生成（SHJ_TLS_DIR_REMOTE，默认开发机用户目录下的
# .shj-tls，在部署目录之外）；CA 私钥与证书私钥不离开开发机，nginx 只挂服务器证书目录。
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
tls_dir_name="${SHJ_TLS_DIR_REMOTE:-.shj-tls}"
remote_path_prefix="${SHJ_REMOTE_PATH_PREFIX:-/opt/homebrew/bin:/usr/local/bin}"
extra_origins="${SHJ_DEPLOY_EXTRA_ORIGINS:-}"

# 部署参数文件（deploy/deploy.conf，进 git）：只取已知键，同名环境变量优先。
conf="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/deploy.conf"
conf_get() { sed -n "s/^$1=\\([0-9A-Za-z._-]*\\)\$/\\1/p" "${conf}" 2>/dev/null | tail -1; }
migrate_wait_s="${SHJ_MIGRATE_WAIT_S:-$(conf_get SHJ_MIGRATE_WAIT_S)}"
# 资产对账定时任务（P2-D12）：间隔、流水窗口、报告保留天数，写进开发机 .env 给 compose 的 reconcile 服务。
reconcile_interval_s="${SHJ_RECONCILE_INTERVAL_S:-$(conf_get SHJ_RECONCILE_INTERVAL_S)}"
reconcile_window="${SHJ_RECONCILE_WINDOW:-$(conf_get SHJ_RECONCILE_WINDOW)}"
reconcile_keep_days="${SHJ_RECONCILE_KEEP_DAYS:-$(conf_get SHJ_RECONCILE_KEEP_DAYS)}"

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
require_plain SHJ_TLS_DIR_REMOTE "${tls_dir_name}" '^[A-Za-z0-9._][A-Za-z0-9._/-]*$'
require_plain SHJ_REMOTE_PATH_PREFIX "${remote_path_prefix}" '^[A-Za-z0-9._/:-]+$'
require_plain SHJ_MIGRATE_WAIT_S "${migrate_wait_s}" '^[1-9][0-9]*$'
require_plain SHJ_RECONCILE_INTERVAL_S "${reconcile_interval_s}" '^[1-9][0-9]*$'
require_plain SHJ_RECONCILE_WINDOW "${reconcile_window}" '^[1-9][0-9]*[hms]$'
require_plain SHJ_RECONCILE_KEEP_DAYS "${reconcile_keep_days}" '^[1-9][0-9]*$'
if [[ -n "${extra_origins}" ]]; then
  require_plain SHJ_DEPLOY_EXTRA_ORIGINS "${extra_origins}" '^[A-Za-z0-9.:/,_-]+$'
fi

# 端口：deploy/PORTS.md 的 P0、P1 行。服务键与 PORTS.md 的 <!-- 键 --> 一一对应。
offset=$((stack * 100))
port_keys=(workbench-api ops-web player-web player-web-tls gameserver gm-api postgres redis)
# macOS 自带 bash 3.2，没有关联数组，用 case。
port() {
  local base
  case "$1" in
    workbench-api) base=18000 ;;
    ops-web) base=18010 ;;
    player-web) base=18020 ;;
    player-web-tls) base=18021 ;;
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
# 本阶段地图（P2-D13）：取自阶段范围清单 maps，冒烟断言它们在健康接口里都是 running（多地图循环由游戏服按配置起）。
stage_maps="$(sed -n '/^maps:/,/^[a-z_]*:/p' "${root}/data/schema/_common/stage_scope.yaml" | sed -n 's/^  - id: \([a-z0-9_]*\)$/\1/p' | tr '\n' ' ')"
# 部署步骤，按执行顺序（deploy_test.sh 核对：迁移先于切换版本；对账在冒烟之后，P2-D13）。
steps=(build packs sync tls stores migrate up smoke reconcile)

if ((dry_run)); then
  echo "host ${host}"
  echo "remote_dir ${remote_dir}"
  echo "project ${project}"
  echo "action ${action}"
  for k in "${port_keys[@]}"; do echo "port $(port "${k}") ${k}"; done
  for s in "${steps[@]}"; do echo "step ${s}"; done
  for m in ${stage_maps}; do echo "expect_map ${m}"; done
  echo "reconcile every ${reconcile_interval_s}s window ${reconcile_window} keep ${reconcile_keep_days}d"
  # P2-D16：资源包去向与将写入 index.html 的根地址、皮肤（细节用 publish_packs.sh、pack_meta.sh 的 --dry-run 看）。
  if [[ -n "${SHJ_PACKS_S3_URI:-}" ]]; then echo "packs object-storage ${SHJ_PACKS_S3_URI}"; else echo "packs same-origin"; fi
  echo "meta shj-pack-base ${SHJ_PACK_BASE_URL:-（不改，packs/）}"
  echo "meta shj-skin ${SHJ_PACK_SKIN:-（不改，不换皮）}"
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
for prog in shj-workbench shj-gameserver shj-reconcile; do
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

# ---- step packs（P2-D16）：配了 SHJ_PACKS_S3_URI 时把资源包传到对象存储（先图后清单）；没配时跳过。
# 两种情况站点里都照旧带一份同域的 packs/（开发机不依赖外网）。
"${root}/deploy/publish_packs.sh" "${root}/web/public/packs"
# 资源包根地址与皮肤（P2-C21）：配了 SHJ_PACK_BASE_URL、SHJ_PACK_SKIN 时改写部署包里 index.html 的两行 meta；没配不改。
"${root}/deploy/pack_meta.sh" "${bundle}/site/web/index.html"

# ---- step sync
echo "[deploy] 同步到 ${host}:${remote_dir}"
"${SSH[@]}" -n -- "${host}" "mkdir -p '${remote_dir}'"
rsync -az --delete -- "${bundle}/bin/" "${host}:${remote_dir}/bin/"
rsync -az --delete -- "${bundle}/site/" "${host}:${remote_dir}/site/"
rsync -az --delete --delete-excluded --exclude '.*' -- "${root}/data/" "${host}:${remote_dir}/data/"
rsync -az -- "${root}/deploy/compose.yaml" "${root}/deploy/nginx.conf" "${root}/deploy/workbench.Dockerfile" \
  "${root}/deploy/gameserver.Dockerfile" "${root}/deploy/gameserver-entry.sh" \
  "${root}/deploy/reconcile.Dockerfile" "${root}/deploy/reconcile-loop.sh" "${host}:${remote_dir}/"
rsync -az -- "${root}/deploy/dockerignore" "${host}:${remote_dir}/.dockerignore"

# ---- step tls：幂等。开发机上没有证书（或证书不覆盖当前地址、不足 30 天到期）才生成，否则跳过。
echo "[deploy] 检查开发机上的内网 CA 与服务器证书"
# 脚本放进变量再经标准输入送到开发机（macOS 自带 bash 3.2 解析不了 $(...) 里的带引号 heredoc）。
read -r -d '' tls_script <<'REMOTE' || true
set -euo pipefail
dir_name="$1"; name="$2"
base="${HOME}/${dir_name}"
umask 077
mkdir -p "${base}/ca" "${base}/site"
ca_key="${base}/ca/ca.key"; ca_crt="${base}/ca/ca.crt"
site_crt="${base}/site/server.crt"; site_key="${base}/site/server.key"
if [ ! -s "${ca_key}" ] || [ ! -s "${ca_crt}" ]; then
  openssl genrsa -out "${ca_key}" 4096 2>/dev/null
  openssl req -x509 -new -key "${ca_key}" -sha256 -days 3650 -subj "/O=shj-dev/CN=shj-dev internal CA" -out "${ca_crt}"
  rm -f "${site_crt}" "${site_key}" "${base}/site/name"
  echo "[tls] 生成内网 CA" >&2
fi
if [ -s "${site_crt}" ] && [ -s "${site_key}" ] && [ "$(cat "${base}/site/name" 2>/dev/null || true)" = "${name}" ] &&
   openssl x509 -in "${site_crt}" -noout -checkend 2592000 >/dev/null; then
  echo "[tls] 服务器证书已存在，跳过" >&2
else
  case "${name}" in
    *[!0-9.]*) san="DNS:${name}" ;;
    *) san="IP:${name}" ;;
  esac
  ext="$(mktemp "${base}/ext.XXXXXX")"
  csr="$(mktemp "${base}/csr.XXXXXX")"
  printf 'subjectAltName=%s,DNS:localhost,IP:127.0.0.1\nbasicConstraints=CA:FALSE\nextendedKeyUsage=serverAuth\n' "${san}" > "${ext}"
  openssl genrsa -out "${site_key}" 2048 2>/dev/null
  openssl req -new -key "${site_key}" -subj "/O=shj-dev/CN=${name}" -out "${csr}"
  openssl x509 -req -in "${csr}" -CA "${ca_crt}" -CAkey "${ca_key}" -CAcreateserial -days 397 -sha256 -extfile "${ext}" -out "${site_crt}" 2>/dev/null
  rm -f "${ext}" "${csr}"
  printf '%s' "${name}" > "${base}/site/name"
  chmod 600 "${site_key}"; chmod 644 "${site_crt}"
  echo "[tls] 签发服务器证书（${name}）" >&2
fi
printf '%s\n' "${base}"
REMOTE
tls_dir="$(printf '%s\n' "${tls_script}" | "${SSH[@]}" -- "${host}" bash -s -- "${tls_dir_name}" "${host##*@}")"
require_plain "开发机 TLS 目录" "${tls_dir}" '^/[A-Za-z0-9._/-]+$'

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
origins="http://${host##*@}:$(port player-web),https://${host##*@}:$(port player-web-tls)"
if [[ -n "${extra_origins}" ]]; then origins="${origins},${extra_origins}"; fi
managed='COMPOSE_PROJECT_NAME|SHJ_DB_PASSWORD|SHJ_REDIS_PASSWORD|SHJ_GM_KEY|SHJ_TELEMETRY_ANON_KEY|SHJ_ALLOWED_ORIGINS|SHJ_DB_PORT|SHJ_REDIS_PORT|SHJ_WORKBENCH_PORT|SHJ_OPS_WEB_PORT|SHJ_PLAYER_WEB_PORT|SHJ_GAMESERVER_PORT|SHJ_GM_PORT|SHJ_PLAYER_TLS_PORT|SHJ_TLS_DIR|SHJ_RECONCILE_INTERVAL_S|SHJ_RECONCILE_WINDOW|SHJ_RECONCILE_KEEP_DAYS'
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
  printf 'SHJ_PLAYER_TLS_PORT=%s\nSHJ_TLS_DIR=%s\n' "$(port player-web-tls)" "${tls_dir}"
  printf 'SHJ_RECONCILE_INTERVAL_S=%s\nSHJ_RECONCILE_WINDOW=%s\nSHJ_RECONCILE_KEEP_DAYS=%s\n' \
    "${reconcile_interval_s}" "${reconcile_window}" "${reconcile_keep_days}"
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
# 迁移容器后台运行并按状态轮询（deploy/migrate_wait.sh），不用 compose run 的附着流：colima 下附着流
# 曾在容器退出后一直不返回。超时、退出码非 0、取不到退出码都按失败；等待上限见 deploy/deploy.conf。
echo "[deploy] 构建游戏服镜像并执行迁移（等待上限 ${migrate_wait_s} 秒）"
"${SSH[@]}" -n -- "${host}" "${remote_env} && docker compose build gameserver 2>&1 | tail -3"
if ! "${SSH[@]}" -- "${host}" "${remote_env} && SHJ_MIGRATE_WAIT_S=${migrate_wait_s} bash -s ${project}" <"${root}/deploy/migrate_wait.sh"; then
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
if ! SHJ_EXPECT_BUILD="${commit}" SHJ_DEV_HOST="${host}" SHJ_STACK="${stack}" "${root}/deploy/smoke.sh"; then
  echo "[deploy] 冒烟没有通过，用 make logs 查看" >&2
  exit 1
fi
# ---- step reconcile（P2-D13）：部署后跑一次资产对账。3（有差异）不让部署失败，1 及其余让部署报告失败；都不回滚。
reconcile_failed=0
"${root}/deploy/post_reconcile.sh" || reconcile_failed=1
echo "[deploy] 玩家网页 https/wss 入口 https://${host##*@}:$(port player-web-tls)/（内网 CA，P1 试玩仍走 http/ws）"
echo "[deploy] 就绪：玩家网页 http://${host##*@}:$(port player-web)/  工作台与 GM 页面 http://${host##*@}:$(port ops-web)/"
echo "[deploy] PostgreSQL ${host##*@}:$(port postgres)  Redis ${host##*@}:$(port redis)"
if ((reconcile_failed)); then
  echo "[deploy] 部署已完成并通过冒烟，但部署后对账没有跑成（见上）；报告失败，未回滚" >&2
  exit 1
fi
