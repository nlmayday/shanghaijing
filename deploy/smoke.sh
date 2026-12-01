#!/usr/bin/env bash
# 部署后冒烟（P1-D12）。在开发机以外的电脑上运行（make deploy 最后一步，也可单独执行）：
#   1. 健康接口经 nginx 返回 200、构建号与配置哈希，不含主机地址
#   2. 登录页可取
#   3. WebSocket 握手（/ws，带玩家站点 Origin）返回 101
#   4. https 健康接口与 wss 握手 101（DEC-2026-138，内网 CA；http/ws 仍可用）
#   5. GM 端口与游戏服直连端口从本机（开发机以外）不可达
#
# 环境变量：SHJ_DEV_HOST（必填）；SHJ_DEV_CA_CERT（开发机内网 CA 的公钥文件，设了就按它校验证书，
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

for p in "${gm}" "${game}"; do
  if curl -s -o /dev/null -m 3 "http://${host}:${p}/" 2>/dev/null; then
    bad "端口 ${p} 从开发机以外可达（应只绑开发机回环）"
  else
    pass "端口 ${p} 从开发机以外不可达"
  fi
done

exit "${fail}"
