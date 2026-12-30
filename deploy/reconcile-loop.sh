#!/bin/sh
# 资产对账定时运行（P2-D12；07_qa/02 §5“每天执行全服实例位置唯一性、钱包总账……对账”）。
# 容器起来先跑一次，之后每 SHJ_RECONCILE_INTERVAL_S 秒跑一次；每次的流水窗口是 SHJ_RECONCILE_WINDOW（如 24h）。
# 工具只开只读事务。报告写到 SHJ_RECONCILE_DIR/reconcile-<UTC 时间>.md，latest.md 指向最新一份，
# 超过 SHJ_RECONCILE_KEEP_DAYS 天的报告删除。有差异（退出码 3）或没跑成（退出码 1）时，工具自己往
# alerts.log 追加一行 JSON 告警并打到标准错误（docker compose logs reconcile 可见）；工具异常退出
# （不是 0、1、3）时由本脚本补一行。三个参数来自 deploy/deploy.conf，经 deploy.sh 写进开发机 .env。
# SHJ_RECONCILE_ONCE=1 只跑一次（脚本测试用）。
set -u
bin="${SHJ_RECONCILE_BIN:-/usr/local/bin/shj-reconcile}"
dir="${SHJ_RECONCILE_DIR:-/var/lib/shj/reconcile}"
config="${SHJ_CONFIG_DIR:-/data/config}"
interval="${SHJ_RECONCILE_INTERVAL_S:-}"
window="${SHJ_RECONCILE_WINDOW:-}"
keep="${SHJ_RECONCILE_KEEP_DAYS:-}"
for v in "${interval}" "${keep}"; do
  case "${v}" in
    '' | *[!0-9]* | 0)
      echo "reconcile-loop: SHJ_RECONCILE_INTERVAL_S 与 SHJ_RECONCILE_KEEP_DAYS 须为正整数" >&2
      exit 2 ;;
  esac
done
case "${window}" in
  '' | *[!0-9hms]*)
    echo "reconcile-loop: SHJ_RECONCILE_WINDOW 须是 24h 这样的时长" >&2
    exit 2 ;;
esac
mkdir -p "${dir}"
while :; do
  at="$(date -u +%Y%m%dT%H%M%SZ)"
  report="reconcile-${at}.md"
  "${bin}" -config "${config}" -since "${window}" -out "${dir}/${report}" -alert-log "${dir}/alerts.log"
  code=$?
  case "${code}" in
    0 | 3) ln -sf "${report}" "${dir}/latest.md" ;;
    1) ;;
    *)
      line="{\"time\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"level\":\"ALERT\",\"event\":\"asset.reconcile.failed\",\"error\":\"shj-reconcile exit ${code}\"}"
      echo "${line}" >&2
      echo "${line}" >>"${dir}/alerts.log" ;;
  esac
  echo "reconcile-loop: ${at} exit ${code}" >&2
  find "${dir}" -name 'reconcile-*.md' -mtime "+${keep}" -exec rm -f {} + 2>/dev/null
  if [ "${SHJ_RECONCILE_ONCE:-0}" = 1 ]; then exit "${code}"; fi
  sleep "${interval}"
done
