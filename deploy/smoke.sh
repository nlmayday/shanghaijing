#!/usr/bin/env bash
# 部署后冒烟（P1-D12）。在开发机以外的电脑上运行（make deploy 最后一步，也可单独执行）：
#   1. 健康接口经 nginx 返回 200、构建号与配置哈希，不含主机地址
#   1a. 设了 SHJ_EXPECT_BUILD（make deploy 会设）时，构建号必须等于这次构建的提交
#   1b. 范围清单里的本阶段地图在健康接口里都是 running（P2-D13，deploy/smoke_maps.sh）
#   2. 登录页可取
#   3. WebSocket 握手（/ws，带玩家站点 Origin）返回 101
#   4. https 健康接口与 wss 握手 101（DEC-2026-138，内网 CA；http/ws 仍可用）
#   5. GM 端口与游戏服直连端口从本机（开发机以外）不可达；运维端口不转发运行时画像
#   6. P2 表、列与约束齐全（只读：ssh 到开发机，在部署目录里 docker compose exec postgres，
#      会话只读，只查系统目录，见 server/internal/persist/smoke_p2.sql；不写库、不传口令）
#
# 环境变量：SHJ_DEV_HOST（必填，ssh 目标也用它）；SHJ_REMOTE_DIR、SHJ_REMOTE_PATH_PREFIX（与 deploy.sh 相同）；SHJ_DEV_CA_CERT（开发机内网 CA 的公钥文件，设了就按它校验证书，
# 没设用 curl -k 只验证连得通）；SHJ_STACK（第几套并行栈，默认 0，端口整体偏移 100）。
set -euo pipefail

host="${SHJ_DEV_HOST:-}"
if [[ -z "${host}" ]]; then
  echo "[smoke] 没有设置 SHJ_DEV_HOST（开发机地址，写在 .env）" >&2
  exit 2
fi
host="${host##*@}"
stack="${SHJ_STACK:-0}"
if [[ ! "${host}" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ || ! "${stack}" =~ ^[0-9]$ ]]; then
  echo "[smoke] SHJ_DEV_HOST 或 SHJ_STACK 的值不受支持" >&2
  exit 2
fi
offset=$((stack * 100))
player=$((18020 + offset))
game=$((18030 + offset))
gm=$((18040 + offset))
player_tls=$((18021 + offset))
site="http://${host}:${player}"
tls_site="https://${host}:${player_tls}"
tls_verify=(-k)
if [[ -n "${SHJ_DEV_CA_CERT:-}" ]]; then tls_verify=(--cacert "${SHJ_DEV_CA_CERT}"); fi

fail=0
pass() { echo "[smoke] ok   $1"; }
bad() { echo "[smoke] FAIL $1"; fail=1; }

health="$(curl -sS -m 5 "${site}/healthz" || true)"
if [[ "${health}" == *'"status":"ok"'* && "${health}" == *'"build":'* && "${health}" == *'"config_hash":'* ]]; then
  pass "健康接口：${health}"
else
  bad "健康接口没有返回 ok、构建号与配置哈希：${health:-无响应}"
fi
if [[ "${health}" == *"${host}"* ]]; then bad "健康接口带出了主机地址"; fi
# 1a. 运行中的构建号等于这次构建的提交（deploy.sh 传 SHJ_EXPECT_BUILD；单独运行冒烟时不设就跳过）。
#     拉取失败时曾静默部署旧代码（总指挥 2026-12-31）。
expect_build="${SHJ_EXPECT_BUILD:-}"
if [[ -n "${expect_build}" ]]; then
  if [[ "${health}" == *"\"build\":\"${expect_build}"* ]]; then
    pass "构建号等于本次部署的提交 ${expect_build}"
  else
    bad "构建号不是本次部署的提交（期望 ${expect_build}）"
  fi
fi

# 本阶段地图（P2-D13）：范围清单 data/schema/_common/stage_scope.yaml 的 maps，健康接口里都必须是 running。
stage_maps="$(sed -n '/^maps:/,/^[a-z_]*:/p' "$(dirname "${BASH_SOURCE[0]}")/../data/schema/_common/stage_scope.yaml" | sed -n 's/^  - id: \([a-z0-9_]*\)$/\1/p' | tr '\n' ' ')"
if [[ -z "${stage_maps}" ]]; then
  bad "读不到范围清单里的本阶段地图"
else
  # shellcheck disable=SC2086
  if maps_out="$("$(dirname "${BASH_SOURCE[0]}")/smoke_maps.sh" "${health}" ${stage_maps})"; then pass "${maps_out#\[smoke\] }"; else bad "${maps_out#\[smoke\] }"; fi
fi

if curl -fsS -m 5 "${site}/" | grep -qi '<!doctype html'; then pass "登录页可取"; else bad "登录页取不到"; fi

ws_code="$(curl -s -o /dev/null -w '%{http_code}' -m 3 --http1.1 \
  -H "Origin: ${site}" -H 'Connection: Upgrade' -H 'Upgrade: websocket' \
  -H 'Sec-WebSocket-Version: 13' -H 'Sec-WebSocket-Key: c2hqLXNtb2tlLWtleS0wMQ==' \
  "${site}/ws" || true)"
if [[ "${ws_code}" == 101 ]]; then pass "WebSocket 握手 101"; else bad "WebSocket 握手返回 ${ws_code}，应为 101"; fi

tls_health="$(curl -sS -m 5 "${tls_verify[@]}" "${tls_site}/healthz" || true)"
if [[ "${tls_health}" == *'"status":"ok"'* && "${tls_health}" == *'"build":'* ]]; then
  pass "https 健康接口可达"
else
  bad "https 健康接口不可达：${tls_health:-无响应}"
fi
wss_code="$(curl -s -o /dev/null -w '%{http_code}' -m 3 --http1.1 "${tls_verify[@]}" \
  -H "Origin: ${tls_site}" -H 'Connection: Upgrade' -H 'Upgrade: websocket' \
  -H 'Sec-WebSocket-Version: 13' -H 'Sec-WebSocket-Key: c2hqLXNtb2tlLWtleS0wMg==' \
  "${tls_site}/ws" || true)"
if [[ "${wss_code}" == 101 ]]; then pass "wss 握手 101"; else bad "wss 握手返回 ${wss_code}，应为 101"; fi

ops="http://${host}:$((18010 + offset))"
lm_player="$(curl -s -o /dev/null -w '%{http_code}' -m 3 "${site}/gm/v1/loop-metrics" || true)"
if [[ "${lm_player}" == 404 ]]; then pass "玩家端口取不到循环指标（404）"; else bad "玩家端口 /gm/v1/loop-metrics 返回 ${lm_player}，应为 404"; fi
lm_ops="$(curl -s -o /dev/null -w '%{http_code}' -m 3 "${ops}/gm/v1/loop-metrics" || true)"
if [[ "${lm_ops}" == 401 ]]; then pass "运维端口循环指标无口令返回 401"; else bad "运维端口 /gm/v1/loop-metrics 无口令返回 ${lm_ops}，应为 401"; fi
# 运行时画像只从开发机回环取（ISS-170，总指挥 2026-12-31）：运维端口不转发 /gm/v1/pprof/。
# 不只看状态码：没转发时 nginx 回工作台页面也是 200，所以看内容开头不是 gzip（pprof 是 gzip 的 protobuf）。
pp_head="$(curl -s -m 5 "${ops}/gm/v1/pprof/heap" 2>/dev/null | head -c 2 | od -An -tx1 | tr -d ' \n' || true)"
if [[ "${pp_head}" != 1f8b ]]; then pass "运维端口取不到运行时画像"; else bad "运维端口 /gm/v1/pprof/heap 返回了 gzip 画像，画像应只能从开发机回环取"; fi

for p in "${gm}" "${game}"; do
  if curl -s -o /dev/null -m 3 "http://${host}:${p}/" 2>/dev/null; then
    bad "端口 ${p} 从开发机以外可达（应只绑开发机回环）"
  else
    pass "端口 ${p} 从开发机以外不可达"
  fi
done

# P2 表与约束（只读）：经 deploy.sh 同一条通道（ssh 到开发机，在部署目录里 docker compose exec postgres），
# 在容器内用本地套接字连库，不传口令；会话设为只读，只查系统目录（server/internal/persist/smoke_p2.sql，放在 server/ 里是为了让 persist 的测试缓存跟踪它）。
# 缺哪个表、列、约束就列出来；ssh 不通也算失败。ssh 目标、部署目录、PATH 前缀与 deploy.sh 用同样的变量与默认值。
ssh_target="${SHJ_DEV_HOST}"
remote_dir="${SHJ_REMOTE_DIR:-work/shanghaijing}"
if ((stack > 0)); then remote_dir="${remote_dir}-${stack}"; fi
remote_path_prefix="${SHJ_REMOTE_PATH_PREFIX:-/opt/homebrew/bin:/usr/local/bin}"
if [[ ! "${ssh_target}" =~ ^[A-Za-z0-9][A-Za-z0-9._@-]*$ || ! "${remote_dir}" =~ ^[A-Za-z0-9._][A-Za-z0-9._/-]*$ ||
  ! "${remote_path_prefix}" =~ ^[A-Za-z0-9._/:-]+$ ]]; then
  echo "[smoke] SHJ_DEV_HOST、SHJ_REMOTE_DIR 或 SHJ_REMOTE_PATH_PREFIX 的值不受支持" >&2
  exit 2
fi
p2_sql="$(grep -v '^--' "$(dirname "${BASH_SOURCE[0]}")/../server/internal/persist/smoke_p2.sql" | tr '\n' ' ')"
p2_missing="$(ssh -o BatchMode=yes -o ConnectTimeout=10 -n -- "${ssh_target}" \
  "export PATH='${remote_path_prefix}':\$PATH; cd '${remote_dir}' && docker compose exec -T -e PGOPTIONS='-c default_transaction_read_only=on' postgres psql -U shj -d shj -X -tA -v ON_ERROR_STOP=1 -c '${p2_sql}'" 2>&1 || true)"
p2_missing="$(tr -s '[:space:]' ' ' <<<"${p2_missing}" | head -c 400)"
p2_missing="${p2_missing# }"
p2_missing="${p2_missing% }"
if [[ "${p2_missing}" == none ]]; then
  pass "P2 表、列与约束齐全（只读检查）"
else
  bad "P2 表或约束缺失或检查没跑成：${p2_missing:-无输出}"
fi

exit "${fail}"
