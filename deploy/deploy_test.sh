#!/usr/bin/env bash
# P0-D02、P1-D12 的脚本测试：部署脚本的演练模式打印出的全部端口都在 18000–18999 之间，
# 且与 deploy/PORTS.md 的 P0、P1 行一致（同一端口、同一服务）；部署步骤先迁移、迁移成功才切换版本；
# nginx 与 compose 的安全要点（X-Real-IP、WebSocket 升级头、GM 端口只绑回环）。演练模式不连开发机。
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
fail=0
pass() { echo "ok   $1"; }
bad() { echo "FAIL $1"; fail=1; }

out="$(SHJ_DEV_HOST=devhost.invalid "${root}/deploy/deploy.sh" --dry-run)"
if [[ "${out}" == *devhost.invalid* ]]; then pass "演练模式读 SHJ_DEV_HOST"; else bad "演练模式没有显示 SHJ_DEV_HOST"; fi

# 演练输出里的端口行：port <端口> <服务键>
printed="$(sed -n 's/^port \([0-9]*\) \([a-z-]*\)$/\1 \2/p' <<<"${out}" | sort)"
if [[ -z "${printed}" ]]; then bad "演练模式没有打印端口"; fi
while read -r port _; do
  [[ -z "${port}" ]] && continue
  if (( port < 18000 || port > 18999 )); then bad "端口 ${port} 不在 18000–18999"; fi
done <<<"${printed}"

# PORTS.md 的 P0、P1 行：| 端口 | 服务（含 `key` 标记） | P0 或 P1 |
expected="$(sed -n 's/^| *\([0-9]*\) *|.*<!-- *\([a-z-]*\) *-->.*| *P[01] *|$/\1 \2/p' "${root}/deploy/PORTS.md" | sort)"
if [[ -z "${expected}" ]]; then bad "PORTS.md 里没有带服务键的 P0、P1 行"; fi
if [[ "${printed}" == "${expected}" ]]; then
  pass "演练端口与 PORTS.md 的 P0、P1 行一致"
else
  bad "演练端口与 PORTS.md 不一致"
  diff <(echo "${printed}") <(echo "${expected}") || true
fi
for key in gameserver gm-api; do
  if grep -q " ${key}\$" <<<"${printed}"; then pass "演练打印 ${key} 端口"; else bad "演练没有打印 ${key} 端口（P1-D12）"; fi
done

# 部署步骤（P1-D12；P2-D16 加 packs：构建后可选上传对象存储）：演练模式按执行顺序打印 step 行；迁移先于切换版本，冒烟在最后。
steps="$(sed -n 's/^step \([a-z-]*\)$/\1/p' <<<"${out}" | tr '\n' ' ')"
if [[ "${steps}" == "build packs sync tls stores migrate up smoke reconcile " ]]; then
  pass "部署步骤：构建、资源包、同步、证书、起存储、迁移、切换、冒烟"
else
  bad "部署步骤顺序是「${steps}」，应为「build packs sync tls stores migrate up smoke reconcile 」"
fi
# 迁移失败必须在切换前退出：deploy.sh 经 migrate_wait.sh 执行迁移，失败时 exit，且出现在 up 之前。
# 迁移不能再用附着方式（compose run --rm … migrate）：colima 下附着流会在容器退出后卡住（2026-12-15）。
if grep -q 'run --rm .*gameserver migrate' "${root}/deploy/deploy.sh"; then
  bad "deploy.sh 仍用附着方式跑迁移（compose run --rm … migrate），应走 migrate_wait.sh"
else
  pass "deploy.sh 不用附着方式跑迁移"
fi
# 等待上限来自 deploy/deploy.conf，不写死在脚本里。
if grep -Eq '^SHJ_MIGRATE_WAIT_S=[1-9][0-9]*$' "${root}/deploy/deploy.conf" 2>/dev/null &&
   grep -q 'deploy.conf' "${root}/deploy/deploy.sh" && ! grep -Eq 'SHJ_MIGRATE_WAIT_S:-[0-9]' "${root}/deploy/deploy.sh" "${root}/deploy/migrate_wait.sh"; then
  pass "迁移等待上限来自 deploy/deploy.conf"
else
  bad "迁移等待上限没有放进 deploy/deploy.conf（或脚本里写了默认秒数）"
fi
if "${root}/deploy/migrate_wait_test.sh" >/dev/null 2>&1; then pass "migrate_wait.sh 行为测试通过"; else bad "migrate_wait.sh 行为测试失败（单独运行 deploy/migrate_wait_test.sh 查看）"; fi
mig_line="$(grep -n 'migrate_wait.sh' "${root}/deploy/deploy.sh" | grep -v '^[0-9]*:#' | head -1 | cut -d: -f1 || true)"
up_line="$(grep -n 'compose .*up -d --build' "${root}/deploy/deploy.sh" | tail -1 | cut -d: -f1 || true)"
if [[ -n "${mig_line}" && -n "${up_line}" ]] && (( mig_line < up_line )) &&
   sed -n "${mig_line},$((mig_line + 3))p" "${root}/deploy/deploy.sh" | grep -q 'exit 1'; then
  pass "迁移在切换版本之前执行，失败即退出"
else
  bad "deploy.sh 没有在 up 之前执行迁移并在失败时退出"
fi

# nginx：账号接口与网关带 X-Real-IP（IP 限流，P1-B03），/ws 透传升级头。
nginx="${root}/deploy/nginx.conf"
for loc in '/shj.v1.AccountService/' '/ws' '/telemetry/' '/healthz'; do
  if grep -q "location [=^~ ]*${loc}" "${nginx}"; then pass "nginx 转发 ${loc}"; else bad "nginx 没有转发 ${loc}"; fi
done
if grep -q 'proxy_set_header X-Real-IP \$remote_addr' "${nginx}"; then pass "nginx 带 X-Real-IP"; else bad "nginx 没有带 X-Real-IP"; fi
if grep -q 'proxy_set_header Upgrade \$http_upgrade' "${nginx}" && grep -q 'proxy_set_header Connection' "${nginx}"; then
  pass "nginx 透传 WebSocket 升级头"
else
  bad "nginx 没有透传 Upgrade/Connection"
fi
# 循环指标（DEC-2026-151②）：只在运维端口转发且只读；玩家端口拒绝 /gm/。
if grep -q 'location = /gm/v1/loop-metrics' "${nginx}" && grep -q 'limit_except GET' "${nginx}"; then pass "nginx 只读转发循环指标"; else bad "nginx 没有只读转发 /gm/v1/loop-metrics"; fi
if grep -q 'location \^~ /gm/' "${nginx}"; then pass "玩家端口拒绝 /gm/"; else bad "玩家端口没有拒绝 /gm/"; fi
# TLS（DEC-2026-138）：nginx 在 PORTS.md 登记的端口上同时提供 https/wss，原 http/ws 不变；
# 证书由内网 CA 在开发机签发，CA 私钥只在开发机、不挂进容器、不进仓库。
if grep -Eq 'listen +8021 +ssl' "${nginx}" && grep -q 'ssl_certificate ' "${nginx}" && grep -q 'ssl_certificate_key ' "${nginx}"; then
  pass "nginx 有 TLS server 块"
else
  bad "nginx 没有 8021 的 TLS server 块（DEC-2026-138）"
fi
if [[ "$(grep -c 'listen 8020;' "${nginx}")" == 1 ]]; then pass "nginx 仍保留 http 8020"; else bad "nginx 的 http 8020 不见了"; fi
if grep -q 'player-web-tls' "${root}/deploy/PORTS.md"; then pass "PORTS.md 登记了 TLS 端口"; else bad "PORTS.md 没有 player-web-tls"; fi
if grep -q 'ca\.key' "${root}/deploy/compose.yaml" "${nginx}"; then bad "CA 私钥出现在 compose 或 nginx 配置里"; else pass "CA 私钥不挂进容器"; fi
if grep -q 'ensure_tls\|step tls' "${root}/deploy/deploy.sh" && grep -q 'ca.key' "${root}/deploy/deploy.sh"; then pass "deploy.sh 有幂等的证书步骤"; else bad "deploy.sh 没有证书步骤"; fi
if ls "${root}"/deploy | grep -Eq '\.(key|pem)$'; then bad "deploy/ 下出现了私钥文件"; else pass "deploy/ 下没有私钥文件"; fi
if grep -q 'https://' "${root}/deploy/smoke.sh" && grep -q 'wss\|player_tls' "${root}/deploy/smoke.sh"; then pass "冒烟脚本检查 https 与 wss"; else bad "冒烟脚本没有 https/wss 检查"; fi
# compose：GM 端口与游戏服直连端口只绑回环（NFR-SEC-004），密钥只从 .env 来。
compose="${root}/deploy/compose.yaml"
if grep -q '"127.0.0.1:${SHJ_GM_PORT' "${compose}"; then pass "GM 端口只绑回环"; else bad "compose 的 GM 端口没有只绑 127.0.0.1"; fi
if grep -q 'SHJ_GM_KEY: ${SHJ_GM_KEY:?' "${compose}" && grep -q 'SHJ_TELEMETRY_ANON_KEY: ${SHJ_TELEMETRY_ANON_KEY:?' "${compose}"; then
  pass "GM 口令与埋点密钥从开发机 .env 注入"
else
  bad "compose 没有从 .env 注入 SHJ_GM_KEY、SHJ_TELEMETRY_ANON_KEY"
fi
if [[ -x "${root}/deploy/smoke.sh" ]] && ! SHJ_DEV_HOST= "${root}/deploy/smoke.sh" >/dev/null 2>&1; then
  pass "冒烟脚本存在，没有 SHJ_DEV_HOST 时拒绝"
else
  bad "deploy/smoke.sh 不存在或没有 SHJ_DEV_HOST 时没有拒绝"
fi

# 冒烟的 P2 检查（只读）：经 ssh 在开发机的部署目录里 docker compose exec postgres，会话只读，
# 只查系统目录（server/internal/persist/smoke_p2.sql），不传口令。下面用假的 ssh 演练：回 none 通过，回缺失列表失败并列出，
# ssh 命令里带只读设置、不含写语句和口令，且把 smoke_p2.sql 里的每个表与约束名都发了过去。
sql="${root}/server/internal/persist/smoke_p2.sql"
if [[ -f "${sql}" ]] && ! grep -v '^--' "${sql}" | grep -Eiq '(insert|update|delete|drop|alter|create|truncate|grant)[[:space:]]'; then
  pass "smoke_p2.sql 只有查询"
else
  bad "smoke_p2.sql 不存在或含写语句"
fi
if grep -q 'default_transaction_read_only=on' "${root}/deploy/smoke.sh" && ! grep -Eq 'PGPASSWORD|db-password|redis-password' "${root}/deploy/smoke.sh"; then
  pass "冒烟的库检查只读且不传口令"
else
  bad "冒烟的库检查没有设只读，或碰了口令"
fi
fake="$(mktemp -d)"
trap 'rm -rf "${fake}"' EXIT
printf '%s\n' '#!/usr/bin/env bash' 'printf "%s\n" "$*" >> "${FAKE_SSH_LOG}"' 'echo "${FAKE_SSH_REPLY}"' >"${fake}/ssh"
chmod +x "${fake}/ssh"
smoke_p2() {
  FAKE_SSH_LOG="${fake}/log" FAKE_SSH_REPLY="$1" PATH="${fake}:${PATH}" SHJ_DEV_HOST=dev@devhost.invalid \
    "${root}/deploy/smoke.sh" 2>&1 || true
}
: >"${fake}/log"
if smoke_p2 none | grep -q 'ok   P2 表、列与约束齐全'; then pass "冒烟：P2 齐全时通过"; else bad "冒烟没有在 P2 齐全时通过"; fi
if smoke_p2 'table:items constraint:items_one_location' | grep -q 'FAIL P2 表或约束缺失.*table:items constraint:items_one_location'; then
  pass "冒烟：缺表与约束时失败并列出"
else
  bad "冒烟没有在缺表与约束时失败并列出"
fi
if smoke_p2 '' | grep -q 'FAIL P2 表或约束缺失或检查没跑成：无输出'; then pass "冒烟：检查没跑成时失败"; else bad "冒烟没有在检查没跑成时失败"; fi
sent="$(cat "${fake}/log")"
missing_names=""
for name in accounts is_test asset_requests containers items wallets wallet_entries kill_settlements equipment_instances item_events \
  asset_requests_pkey kill_settlements_pkey wallet_entries_leg_uq wallets_balance_non_negative items_one_location items_single_piece; do
  [[ "${sent}" == *"${name}"* ]] || missing_names="${missing_names} ${name}"
done
if [[ -z "${missing_names}" ]]; then pass "冒烟把 P2 的表、列、约束名都发给了数据库"; else bad "冒烟没有检查：${missing_names}"; fi
if [[ "${sent}" == *'default_transaction_read_only=on'* && "${sent}" == *'dev@devhost.invalid'* && "${sent}" == *'docker compose exec -T'* ]]; then
  pass "冒烟的库检查走 ssh、compose exec，会话只读"
else
  bad "冒烟的 ssh 命令不对：${sent}"
fi

# 第二套栈整体偏移 100（PORTS.md 末段）
shifted="$(SHJ_DEV_HOST=devhost.invalid SHJ_STACK=1 "${root}/deploy/deploy.sh" --dry-run | sed -n 's/^port \([0-9]*\) .*/\1/p' | sort -n | head -1)"
if [[ "${shifted}" == 18100 ]]; then pass "SHJ_STACK=1 时端口整体偏移 100"; else bad "SHJ_STACK=1 的最小端口是 ${shifted}，应为 18100"; fi

if SHJ_DEV_HOST= "${root}/deploy/deploy.sh" --dry-run >/dev/null 2>&1; then bad "没有 SHJ_DEV_HOST 时没有拒绝"; else pass "没有 SHJ_DEV_HOST 时拒绝"; fi

# P2-D16：资源包可选上传对象存储。演练列出上传顺序：先图片、再帧表等数据、皮肤清单、最后 manifest.json。
packs_tmp="$(mktemp -d)"
trap 'rm -rf "${packs_tmp}"' EXIT
for f in manifest.json licenses.json icons/A_B_C_ICON_V001.0123abcd.webp sprites/M_A_B_SPRITE_V001.89abcdef.webp \
  sprites/M_A_B_SPRITE_V001.fedcba98.json skins/xue/manifest.json skins/xue/sprites/M_A_B_SPRITE_V001.11223344.webp \
  _wip/qmj/x.png; do
  mkdir -p "$(dirname "${packs_tmp}/${f}")" && : >"${packs_tmp}/${f}"
done
publish="${root}/deploy/publish_packs.sh"
plan_out="$(env -u SHJ_PACKS_S3_URI "${publish}" --dry-run "${packs_tmp}" 2>&1)" || bad "publish_packs.sh 演练失败：${plan_out}"
uploads="$(sed -n 's/^upload \([^ ]*\) .*/\1/p' <<<"${plan_out}")"
if [[ "$(tail -1 <<<"${uploads}")" == "manifest.json" && "$(tail -2 <<<"${uploads}" | head -1)" == "skins/xue/manifest.json" ]]; then
  pass "上传演练：皮肤清单在倒数第二、manifest.json 最后"
else
  bad "上传演练顺序不对：${uploads}"
fi
last_image="$(grep -n '\.webp$' <<<"${uploads}" | tail -1 | cut -d: -f1 || true)"
first_json="$(grep -n '\.json$' <<<"${uploads}" | head -1 | cut -d: -f1 || true)"
if [[ -n "${last_image}" && -n "${first_json}" ]] && ((last_image < first_json)); then pass "上传演练：图片都在帧表与清单之前"; else bad "上传演练：有图片排在 JSON 之后"; fi
if grep -q '_wip' <<<"${uploads}"; then bad "上传演练包含了 _wip 工作目录"; else pass "上传演练不含 _ 开头的工作目录"; fi
if grep -q '^target 未配置' <<<"${plan_out}"; then pass "没配对象存储时演练写明未配置"; else bad "演练没有写明对象存储未配置"; fi
same_origin="$(env -u SHJ_PACKS_S3_URI "${publish}" "${packs_tmp}" 2>&1)" || bad "没配对象存储时 publish_packs.sh 失败了"
if [[ "${same_origin}" == *同域* ]] && ! grep -q '^upload ' <<<"${same_origin}"; then pass "没配对象存储时不上传，照旧同域部署"; else bad "没配对象存储时的输出不对：${same_origin}"; fi
configured="$(SHJ_PACKS_S3_URI=s3://bucket.invalid/shj/packs "${publish}" --dry-run "${packs_tmp}" 2>&1)" || bad "配了对象存储的演练失败：${configured}"
if grep -q '^target s3://bucket.invalid/shj/packs$' <<<"${configured}"; then pass "演练显示上传目标"; else bad "演练没有显示上传目标：${configured}"; fi
if SHJ_PACKS_S3_URI='https://x/;rm' "${publish}" --dry-run "${packs_tmp}" >/dev/null 2>&1; then bad "不合格的 SHJ_PACKS_S3_URI 没有被拒绝"; else pass "拒绝不合格的 SHJ_PACKS_S3_URI"; fi
if grep -q 'publish_packs.sh' "${root}/deploy/deploy.sh"; then pass "deploy.sh 调用 publish_packs.sh"; else bad "deploy.sh 没有调用 publish_packs.sh"; fi
# P2-D16 与 P2-C21：资源包根地址与皮肤写在 dist/index.html 的两行 meta，部署时按环境变量可选改写。
meta="${root}/deploy/pack_meta.sh"
page="${packs_tmp}/index.html"
write_page() {
  printf '<head>\n    <meta name="shj-pack-base" content="packs/" />\n    <meta name="shj-skin" content="" />\n</head>\n' >"${page}"
}
write_page
before="$(cat "${page}")"
none_out="$(env -u SHJ_PACK_BASE_URL -u SHJ_PACK_SKIN "${meta}" "${page}" 2>&1)" || bad "没配根地址时 pack_meta.sh 失败：${none_out}"
if [[ "$(cat "${page}")" == "${before}" ]]; then pass "没配根地址与皮肤时不改 index.html"; else bad "没配时改了 index.html"; fi
dry_meta="$(SHJ_PACK_BASE_URL=https://cdn.invalid/shj/packs/ SHJ_PACK_SKIN=xue "${meta}" --dry-run "${page}" 2>&1)" || bad "pack_meta.sh 演练失败：${dry_meta}"
if grep -q '^meta shj-pack-base https://cdn.invalid/shj/packs/$' <<<"${dry_meta}" && grep -q '^meta shj-skin xue$' <<<"${dry_meta}" && [[ "$(cat "${page}")" == "${before}" ]]; then
  pass "演练列出将写入的根地址与皮肤，不改文件"
else
  bad "pack_meta.sh 演练输出不对或改了文件：${dry_meta}"
fi
SHJ_PACK_BASE_URL=https://cdn.invalid/shj/packs/ SHJ_PACK_SKIN=xue "${meta}" "${page}" >/dev/null 2>&1 || bad "pack_meta.sh 改写失败"
if grep -q '<meta name="shj-pack-base" content="https://cdn.invalid/shj/packs/" />' "${page}" && grep -q '<meta name="shj-skin" content="xue" />' "${page}"; then
  pass "按环境变量改写 index.html 的两行 meta"
else
  bad "index.html 没有改对：$(cat "${page}")"
fi
write_page
SHJ_PACK_BASE_URL=../packs/ "${meta}" "${page}" >/dev/null 2>&1 || bad "相对路径的根地址被拒绝了"
if grep -q 'content="../packs/"' "${page}" && grep -q '<meta name="shj-skin" content="" />' "${page}"; then pass "只配根地址时只改根地址（相对路径可用）"; else bad "只配根地址时改错了：$(cat "${page}")"; fi
for badv in 'https://cdn.invalid/packs' 'javascript:alert(1)/' 'https://x/"onload=/' '//cdn.invalid/packs/'; do
  write_page
  if SHJ_PACK_BASE_URL="${badv}" "${meta}" "${page}" >/dev/null 2>&1; then bad "不合格的根地址 ${badv} 没有被拒绝"; else pass "拒绝不合格的根地址 ${badv}"; fi
done
if SHJ_PACK_SKIN='xue"><x' "${meta}" "${page}" >/dev/null 2>&1; then bad "不合格的皮肤名没有被拒绝"; else pass "拒绝不合格的皮肤名"; fi
printf '<head></head>\n' >"${page}"
if SHJ_PACK_BASE_URL=packs/ "${meta}" "${page}" >/dev/null 2>&1; then bad "index.html 没有 meta 时没有报错"; else pass "index.html 没有 meta 时报错"; fi
if grep -q 'pack_meta.sh' "${root}/deploy/deploy.sh"; then pass "deploy.sh 调用 pack_meta.sh"; else bad "deploy.sh 没有调用 pack_meta.sh"; fi

for v in SHJ_PACKS_S3_URI SHJ_PACKS_S3_ENDPOINT SHJ_PACKS_ACCESS_KEY_ID SHJ_PACKS_SECRET_ACCESS_KEY SHJ_PACK_BASE_URL SHJ_PACK_SKIN; do
  if grep -Eq "^${v}=$" "${root}/.env.example"; then pass ".env.example 有 ${v}（空占位）"; else bad ".env.example 缺 ${v} 或填了值"; fi
done

# P2-D12：资产对账每日定时。参数在 deploy.conf，经 deploy.sh 写进开发机 .env；compose 的 reconcile 服务
# 只读挂配置、报告进卷；deploy.sh 构建并同步它的二进制与镜像文件。
if grep -Eq '^SHJ_RECONCILE_INTERVAL_S=[1-9][0-9]*$' "${root}/deploy/deploy.conf" &&
   grep -Eq '^SHJ_RECONCILE_WINDOW=[1-9][0-9]*[hms]$' "${root}/deploy/deploy.conf" &&
   grep -Eq '^SHJ_RECONCILE_KEEP_DAYS=[1-9][0-9]*$' "${root}/deploy/deploy.conf"; then
  pass "对账间隔、窗口、保留天数在 deploy.conf"
else
  bad "deploy.conf 缺对账参数（SHJ_RECONCILE_INTERVAL_S、SHJ_RECONCILE_WINDOW、SHJ_RECONCILE_KEEP_DAYS）"
fi
if grep -q '^reconcile every 86400s window 24h keep 30d$' <<<"${out}"; then pass "演练显示对账定时参数"; else bad "演练没有显示对账定时参数"; fi
if grep -q 'shj-gameserver shj-reconcile' "${root}/deploy/deploy.sh" && grep -q 'reconcile-loop.sh' "${root}/deploy/deploy.sh" &&
   grep -q 'SHJ_RECONCILE_INTERVAL_S=%s' "${root}/deploy/deploy.sh" && grep -q '^!bin/shj-reconcile$' "${root}/deploy/dockerignore"; then
  pass "deploy.sh 构建、同步对账工具并写入定时参数"
else
  bad "deploy.sh 没有构建或同步 shj-reconcile、reconcile-loop.sh，或没写定时参数"
fi
if grep -q '^  reconcile:$' "${compose}" && grep -q 'dockerfile: reconcile.Dockerfile' "${compose}" &&
   grep -q 'SHJ_RECONCILE_INTERVAL_S: ${SHJ_RECONCILE_INTERVAL_S:?' "${compose}" && grep -q 'reconcile:/var/lib/shj/reconcile' "${compose}"; then
  pass "compose 有 reconcile 服务，参数从 .env 来，报告进卷"
else
  bad "compose 没有 reconcile 服务或参数、卷不对"
fi
rec_tmp="$(mktemp -d)"
printf '%s\n' '#!/bin/sh' 'echo "$*" >> "${FAKE_REC_LOG}"' 'exit "${FAKE_REC_EXIT}"' >"${rec_tmp}/fake-reconcile"
chmod +x "${rec_tmp}/fake-reconcile"
rec_run() {
  FAKE_REC_LOG="${rec_tmp}/args" FAKE_REC_EXIT="$1" SHJ_RECONCILE_BIN="${rec_tmp}/fake-reconcile" \
    SHJ_RECONCILE_DIR="${rec_tmp}/out" SHJ_CONFIG_DIR=/cfg SHJ_RECONCILE_INTERVAL_S=86400 SHJ_RECONCILE_WINDOW=24h \
    SHJ_RECONCILE_KEEP_DAYS=30 SHJ_RECONCILE_ONCE=1 "${root}/deploy/reconcile-loop.sh" 2>/dev/null
}
rec_run 3 || true
if grep -q -- '-config /cfg -since 24h -out .*/out/reconcile-.*\.md -alert-log .*/out/alerts.log' "${rec_tmp}/args" &&
   [[ -L "${rec_tmp}/out/latest.md" ]]; then
  pass "对账循环按窗口跑工具、写报告与告警日志路径、latest.md 指向报告"
else
  bad "对账循环的调用参数或 latest.md 不对：$(cat "${rec_tmp}/args" 2>/dev/null)"
fi
rec_run 139 || true
if grep -q '"event":"asset.reconcile.failed".*exit 139' "${rec_tmp}/out/alerts.log" 2>/dev/null; then
  pass "工具异常退出时对账循环补写告警"
else
  bad "工具异常退出时 alerts.log 没有告警"
fi
if SHJ_RECONCILE_BIN=/bin/true SHJ_RECONCILE_DIR="${rec_tmp}/x" SHJ_RECONCILE_INTERVAL_S=0 SHJ_RECONCILE_WINDOW=24h \
  SHJ_RECONCILE_KEEP_DAYS=30 SHJ_RECONCILE_ONCE=1 "${root}/deploy/reconcile-loop.sh" 2>/dev/null; then
  bad "对账循环接受了间隔 0"
else
  pass "对账循环拒绝不合格的间隔"
fi
rm -rf "${rec_tmp}"


# P2-D13：部署冒烟断言健康接口里本阶段地图都在 running；部署后自动跑一次对账（退出码 0 无差异、3 有差异、其余失败）。
# 本阶段地图取自 data/schema/_common/stage_scope.yaml 的 maps（演练模式打印 expect_map 行）。
scope_maps="$(sed -n '/^maps:/,/^[a-z_]*:/p' "${root}/data/schema/_common/stage_scope.yaml" | sed -n 's/^  - id: \([a-z0-9_]*\)$/\1/p' | tr '\n' ' ')"
printed_maps="$(sed -n 's/^expect_map \([a-z0-9_]*\)$/\1/p' <<<"${out}" | tr '\n' ' ')"
if [[ -n "${scope_maps}" && "${printed_maps}" == "${scope_maps}" ]]; then pass "演练打印本阶段地图（${printed_maps}）"; else bad "演练打印的本阶段地图「${printed_maps}」与范围清单「${scope_maps}」不一致"; fi
steps="$(sed -n 's/^step \([a-z-]*\)$/\1/p' <<<"${out}" | tr '\n' ' ')"
if [[ "${steps}" == "build packs sync tls stores migrate up smoke reconcile " ]]; then pass "部署步骤以对账收尾"; else bad "部署步骤「${steps}」应以 smoke reconcile 结尾"; fi

maps_check="${root}/deploy/smoke_maps.sh"
run_maps() { "${maps_check}" "$1" w01 w02 town01 2>&1; }
ok_body='{"status":"ok","build":"b","config_hash":"h","maps":[{"map_id":"w01","state":"running"},{"map_id":"w02","state":"running"},{"map_id":"town01","state":"running"}]}'
if [[ -x "${maps_check}" ]] && run_maps "${ok_body}" >/dev/null; then pass "冒烟地图检查：本阶段地图都在 running 时通过"; else bad "冒烟地图检查没有在地图齐全时通过"; fi
if out_m="$(run_maps '{"status":"ok","maps":[{"map_id":"w01","state":"running"},{"map_id":"w02","state":"running"}]}')"; then bad "缺一张地图时冒烟地图检查通过了"; elif grep -q 'town01' <<<"${out_m}"; then pass "冒烟地图检查：缺地图时失败并点名"; else bad "缺地图时没有点名 town01"; fi
if out_m="$(run_maps '{"status":"degraded","maps":[{"map_id":"w01","state":"running"},{"map_id":"w02","state":"stopped"},{"map_id":"town01","state":"running"}]}')"; then bad "地图停转时冒烟地图检查通过了"; elif grep -q 'w02' <<<"${out_m}"; then pass "冒烟地图检查：地图没在 running 时失败并点名"; else bad "地图停转时没有点名 w02"; fi
if run_maps '' >/dev/null; then bad "健康接口无响应时冒烟地图检查通过了"; else pass "冒烟地图检查：无响应时失败"; fi
if grep -q 'smoke_maps.sh' "${root}/deploy/smoke.sh" && grep -q 'stage_scope.yaml' "${root}/deploy/smoke.sh"; then pass "smoke.sh 调用地图检查并读范围清单"; else bad "smoke.sh 没有调用 smoke_maps.sh 或没有读范围清单"; fi
# GM 端口只在内网：compose 里 gm-api 只绑回环，冒烟从外部探测不可达。
if grep -q '127.0.0.1:${SHJ_GM_PORT' "${root}/deploy/compose.yaml" && grep -q 'for p in "${gm}" "${game}"' "${root}/deploy/smoke.sh"; then pass "GM 端口只绑回环且冒烟探测不可达"; else bad "GM 端口绑定或冒烟探测不对"; fi
# 迁移从 P1 的库前向执行：persist 里有该测试，冒烟的 P2 表检查读 smoke_p2.sql。
if grep -rq 'func TestMigrationsForwardFromP1' "${root}/server/internal/persist"; then pass "有迁移从 P1 库前向执行的测试"; else bad "没有 TestMigrationsForwardFromP1"; fi

post="${root}/deploy/post_reconcile.sh"
rec_after() {
  SHJ_RECONCILE_CMD="exit $1" "${post}" 2>&1
}
if [[ -x "${post}" ]]; then
  r0=0; o0="$(rec_after 0)" || r0=$?
  r3=0; o3="$(rec_after 3)" || r3=$?
  r1=0; o1="$(rec_after 1)" || r1=$?
  r2=0; o2="$(rec_after 2)" || r2=$?
  if ((r0 == 0)) && grep -q '无差异' <<<"${o0}"; then pass "部署后对账：退出码 0 打印无差异、部署成功"; else bad "对账退出码 0 的处理不对（${r0}）：${o0}"; fi
  if ((r3 == 0)) && grep -q '有差异' <<<"${o3}"; then pass "部署后对账：退出码 3 打印有差异、部署不失败"; else bad "对账退出码 3 的处理不对（${r3}）：${o3}"; fi
  if ((r1 != 0)) && grep -q '没有跑成' <<<"${o1}"; then pass "部署后对账：退出码 1 让部署报告失败"; else bad "对账退出码 1 的处理不对（${r1}）：${o1}"; fi
  if ((r2 != 0)); then pass "部署后对账：其余退出码按失败"; else bad "对账退出码 2 没有按失败处理"; fi
  # 总指挥 2026-12-30：有差异时醒目打印“对账有差异 N 条”（N 取自 shj-reconcile 自己打印的条数）。
  r5=0; o5="$(SHJ_RECONCILE_CMD='echo "shj-reconcile: 5 条差异，报告 reports/reconcile.md" >&2; exit 3' "${post}" 2>&1)" || r5=$?
  if ((r5 == 0)) && grep -q '对账有差异 5 条' <<<"${o5}"; then pass "部署后对账：有差异时打印“对账有差异 N 条”"; else bad "有差异时没有打印“对账有差异 5 条”（${r5}）：${o5}"; fi
  r6=0; o6="$(SHJ_RECONCILE_CMD='exit 3' "${post}" 2>&1)" || r6=$?
  if ((r6 == 0)) && grep -q '对账有差异 ? 条' <<<"${o6}"; then pass "部署后对账：取不到条数时打印“对账有差异 ? 条”"; else bad "取不到条数时没有打印“对账有差异 ? 条”（${r6}）：${o6}"; fi
else
  bad "deploy/post_reconcile.sh 不存在"
fi
dl="$(grep -n 'post_reconcile.sh' "${root}/deploy/deploy.sh" | grep -v '^[0-9]*:#' | head -1 | cut -d: -f1 || true)"
sl="$(grep -n 'deploy/smoke.sh' "${root}/deploy/deploy.sh" | grep -v '^[0-9]*:#' | head -1 | cut -d: -f1 || true)"
if [[ -n "${dl}" && -n "${sl}" ]] && ((dl > sl)) && ! sed -n "${dl},\$p" "${root}/deploy/deploy.sh" | grep -Eq 'compose .*(down|rollback)'; then
  pass "deploy.sh 在冒烟之后跑对账，不回滚"
else
  bad "deploy.sh 没有在冒烟之后调用 post_reconcile.sh，或对账失败后回滚"
fi

# 部署后核对开发机上运行的构建号等于这次构建的提交（总指挥 2026-12-31：拉取失败时曾静默部署旧代码）
if grep -q 'SHJ_EXPECT_BUILD' "${root}/deploy/smoke.sh" && grep -q 'SHJ_EXPECT_BUILD="${commit}"' "${root}/deploy/deploy.sh"; then pass "冒烟核对运行中的构建号等于本次构建的提交"; else bad "冒烟没有核对构建号，或 deploy.sh 没有把本次提交传给冒烟"; fi
smoke_out="$(SHJ_EXPECT_BUILD=deadbeef0000 SHJ_DEV_HOST=127.0.0.1 SHJ_STACK=9 timeout 60 "${root}/deploy/smoke.sh" 2>&1 || true)"
if [[ "${smoke_out}" == *'构建号不是本次部署的提交'* ]]; then pass "构建号不符时冒烟报失败"; else bad "构建号不符时冒烟没有报失败"; fi

exit "${fail}"
