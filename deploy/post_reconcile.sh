#!/usr/bin/env bash
# 部署后自动对账（P2-D13）：跑一次 make reconcile，按退出码处理，结果打印出来。
#   0 无差异        → 部署成功
#   3 有差异        → 打印“有差异”，部署不因此失败（差异由对账报告与告警日志跟进）
#   1 及其余        → 打印“没有跑成”，返回非零，让部署报告失败；不回滚（版本已切换，对账只读不改库）
# 环境变量 SHJ_RECONCILE_CMD 可换掉要跑的命令（测试用）；默认 make -C <仓库根> reconcile。
set -uo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cmd="${SHJ_RECONCILE_CMD:-make -C '${root}' reconcile}"
echo "[deploy] 部署后对账（make reconcile）"
# 输出照常显示，同时留一份用来取差异条数（shj-reconcile 打印“shj-reconcile: N 条差异，报告 …”）。
out="$(mktemp)"
trap 'rm -f "${out}"' EXIT
bash -c "${cmd}" 2>&1 | tee "${out}"
code=${PIPESTATUS[0]}
case "${code}" in
  0) echo "[deploy] 对账：无差异" ;;
  3)
    n="$(sed -n 's/.*shj-reconcile: \([0-9][0-9]*\) 条差异.*/\1/p' "${out}" | tail -1)"
    # 总指挥 2026-12-30：有差异不挡部署，但要醒目打印条数；开发机资产差异按第一优先级查。
    echo "[deploy] !!!!!!!! 对账有差异 ${n:-?} 条（第一优先级，报告 reports/reconcile.md，告警日志见对账卷）!!!!!!!!"
    echo "[deploy] 对账：有差异（退出码 3，部署不因此失败）"
    code=0 ;;
  *)
    echo "[deploy] 对账：没有跑成（退出码 ${code}）；版本已切换，不回滚，用 make reconcile 单独复跑" >&2 ;;
esac
exit "${code}"
