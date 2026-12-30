#!/usr/bin/env bash
# 冒烟的地图检查（P2-D13）：健康接口 JSON 里本阶段每张地图都必须在，且状态是 running。
#   smoke_maps.sh '<healthz 返回的 JSON>' <地图ID>...
# 缺哪张、哪张没在 running 就列出来，退出码 1；健康接口无响应也是 1。只读，不碰口令。
set -euo pipefail

body="${1-}"
shift || true
if [[ $# -eq 0 ]]; then
  echo "[smoke] 没有给出本阶段地图清单" >&2
  exit 2
fi
if [[ -z "${body}" ]]; then
  echo "[smoke] 健康接口无响应，无法核对地图"
  exit 1
fi
# 健康接口只吐一行紧凑 JSON：{"map_id":"w01","state":"running"}，逐项取出来比对。
bad=()
for id in "$@"; do
  if [[ ! "${id}" =~ ^[a-z0-9_]+$ ]]; then
    echo "[smoke] 地图 ID 不合法：${id}" >&2
    exit 2
  fi
  if [[ "${body}" == *"\"map_id\":\"${id}\",\"state\":\"running\""* ]]; then continue; fi
  if [[ "${body}" == *"\"map_id\":\"${id}\""* ]]; then bad+=("${id}（没有在 running）"); else bad+=("${id}（健康接口里没有）"); fi
done
if ((${#bad[@]} > 0)); then
  echo "[smoke] 本阶段地图异常：${bad[*]}"
  exit 1
fi
echo "[smoke] 本阶段地图都在 running：$*"
