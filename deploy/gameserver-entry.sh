#!/bin/sh
# 游戏服容器入口（P1-D12）。GM 接口只许监听回环或内网地址（gmapi.Listen 拒绝 0.0.0.0），
# 容器里取本容器在 compose 网络上的地址（Docker 网段是私有地址）；端口映射只绑开发机回环。
set -eu
if [ "${1:-serve}" = serve ] && [ -z "${SHJ_GM_ADDR:-}" ]; then
  ip="$(hostname -i | awk '{print $1}')"
  SHJ_GM_ADDR="${ip}:8040"
  export SHJ_GM_ADDR
fi
exec /usr/local/bin/shj-gameserver "$@"
